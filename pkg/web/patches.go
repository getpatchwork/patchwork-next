// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/uptrace/bun"

	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/events"
	"github.com/getpatchwork/patchwork/pkg/mbox"
)

func (h *webHandler) PatchList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.GetQueries(ctx)
	linkname := urlParam(r, "linkname")

	project, err := q.GetProjectByLinkname(linkname)
	if err != nil {
		notFoundPage(w)
		return
	}

	params := r.URL.Query()
	if query := cleanPatchListParams(params).Encode(); query != params.Encode() {
		location := r.URL.EscapedPath()
		if query != "" {
			location += "?" + query
		}
		http.Redirect(w, r, location, http.StatusFound)
		return
	}
	page, _ := strconv.Atoi(params.Get("page"))
	if page < 1 {
		page = 1
	}
	perPage := h.cfg.Http.WebPageSize

	user := getWebUser(r)
	if user != nil && user.ItemsPerPage > 0 {
		perPage = user.ItemsPerPage
	}
	if perPage > h.cfg.Http.WebPageMax {
		perPage = h.cfg.Http.WebPageMax
	}

	sq := q.Select((*db.Patch)(nil)).
		Column("id", "msgid", "date", "submitter_id", "project_id",
			"name", "state_id", "delegate_id", "archived", "series_id").
		Where("project_id = ?", project.ID)

	var filters []appliedFilter
	baseQuery := fmt.Sprintf("/project/%s/list", linkname)

	sq, filters = applyWebFilters(q.Ctx, q.DB, sq, params, baseQuery)

	sort := params.Get("order")
	if sort == "" {
		sort = "-date"
	}
	sq = applySort(sq, sort)

	total, err := sq.Count(q.Ctx)
	if err != nil {
		serverErrorPage(w, "count patches", err)
		return
	}
	totalPages := (int(total) + perPage - 1) / perPage
	if page > totalPages && totalPages > 0 {
		page = totalPages
	}

	var patches []db.Patch
	err = sq.Relation("Submitter").Relation("State").Relation("Delegate").
		Offset(int64((page-1)*perPage)).Limit(int64(perPage)).Scan(q.Ctx, &patches)
	if err != nil {
		serverErrorPage(w, "list patches", err)
		return
	}

	if err = loadWebPatchDetails(q, patches); err != nil {
		serverErrorPage(w, "load patch details", err)
		return
	}

	var tagAbbrevs []string
	err = q.Select((*db.Tag)(nil)).Column("abbrev").
		Where("show_column = ?", true).OrderExpr("id ASC").
		Scan(q.Ctx, &tagAbbrevs)
	if err != nil {
		serverErrorPage(w, "list tags", err)
		return
	}

	seriesNames := make(map[int]string)
	var seriesIDs []int
	for _, p := range patches {
		if p.SeriesID != nil {
			seriesIDs = append(seriesIDs, *p.SeriesID)
		}
	}
	if len(seriesIDs) > 0 {
		type nameRow struct {
			ID   int     `bun:"id"`
			Name *string `bun:"name"`
		}
		var rows []nameRow
		q.Select((*db.Series)(nil)).
			Column("id", "name").
			Where("id IN ?", bun.Tuple(seriesIDs)).
			Scan(q.Ctx, &rows)
		for _, r := range rows {
			if r.Name != nil {
				seriesNames[r.ID] = *r.Name
			}
		}
	}

	qp := url.Values{}
	if sort != "-date" {
		qp.Set("order", sort)
	}
	for k, v := range params {
		if k != "page" && k != "order" {
			qp[k] = v
		}
	}

	states, err := q.ListStates()
	if err != nil {
		serverErrorPage(w, "list states", err)
		return
	}

	var bundles []db.Bundle
	if user := getWebUser(r); user != nil {
		bundles, err = q.ListUserBundles(user.ID)
		if err != nil {
			serverErrorPage(w, "list bundles", err)
			return
		}
	}

	delegates, err := q.ListProjectMaintainers(project.ID)
	if err != nil {
		serverErrorPage(w, "list delegates", err)
		return
	}

	data := patchListData{
		PC:          h.projectPageCtx(r, project),
		Project:     *project,
		User:        user,
		Patches:     patches,
		Filters:     filters,
		Sort:        sort,
		Page:        page,
		PerPage:     perPage,
		Total:       int(total),
		TotalPages:  totalPages,
		BaseQuery:   qp,
		SeriesNames: seriesNames,
		TagAbbrevs:  tagAbbrevs,
		Bundles:     bundles,
		States:      states,
		Delegates:   delegates,
	}
	patchListPage(data).Render(ctx, w)
}

func (h *webHandler) PatchListAction(w http.ResponseWriter, r *http.Request) {
	if !requireLogin(w, r) {
		return
	}
	ctx := r.Context()
	q := db.GetQueries(ctx)
	user := getWebUser(r)
	linkname := urlParam(r, "linkname")

	if !h.validateCSRF(r) {
		http.Redirect(w, r, "/project/"+linkname+"/list", http.StatusFound)
		return
	}

	r.ParseForm()
	action := r.FormValue("action")
	patchIDs := r.Form["patch_id"]

	if len(patchIDs) == 0 {
		http.Redirect(w, r, "/project/"+linkname+"/list", http.StatusFound)
		return
	}

	project, err := q.GetProjectByLinkname(linkname)
	if err != nil {
		notFoundPage(w)
		return
	}

	switch action {
	case "update":
		uq := q.Update((*db.Patch)(nil)).
			Where("id IN ?", bun.Tuple(patchIDs)).
			Where("project_id = ?", project.ID)
		// Maintainers may update any patch in the project; other users
		// may only update patches they submitted or were delegated.
		if !q.IsMaintainer(user, project.ID) {
			uq = uq.Where(
				"(submitter_id IN (SELECT id FROM person WHERE user_id = ?) OR delegate_id = ?)",
				user.ID, user.ID)
		}
		changed := false
		stateID, _ := strconv.Atoi(r.FormValue("change_state"))
		if stateID > 0 {
			uq = uq.Set("state_id = ?", stateID)
			changed = true
		}
		var delegateID *int
		delegateUpdated := false
		if del := r.FormValue("change_delegate"); del == "clear" {
			uq = uq.Set("delegate_id = NULL")
			delegateUpdated = true
			changed = true
		} else if id, _ := strconv.Atoi(del); id > 0 {
			delegateID = &id
			uq = uq.Set("delegate_id = ?", id)
			delegateUpdated = true
			changed = true
		}
		switch r.FormValue("change_archive") {
		case "true":
			uq = uq.Set("archived = ?", true)
			changed = true
		case "false":
			uq = uq.Set("archived = ?", false)
			changed = true
		}
		var patches []db.Patch
		if stateID > 0 || delegateUpdated {
			sq := q.Select(&patches).
				Relation("State").Relation("Project").Relation("Submitter").
				Where("patch.id IN ?", bun.Tuple(patchIDs)).
				Where("patch.project_id = ?", project.ID)
			if !q.IsMaintainer(user, project.ID) {
				sq = sq.Where(
					"(patch.submitter_id IN (SELECT id FROM person WHERE user_id = ?) OR patch.delegate_id = ?)",
					user.ID, user.ID)
			}
			if err := sq.Scan(ctx); err != nil {
				serverErrorPage(w, "load patches", err)
				return
			}
		}
		if !changed {
			break
		}
		if _, err := uq.Exec(ctx); err != nil {
			serverErrorPage(w, "update patches", err)
			return
		}
		var state *db.State
		if stateID > 0 && len(patches) > 0 {
			state = &db.State{}
			if err := q.Select(state).Where("id = ?", stateID).Scan(ctx); err != nil {
				serverErrorPage(w, "load state", err)
				return
			}
		}
		for i := range patches {
			patch := &patches[i]
			oldState := patch.State
			oldDelegateID := patch.DelegateID
			stateChanged := state != nil && (oldState == nil || oldState.ID != stateID)
			delegateChanged := delegateUpdated && ((oldDelegateID == nil) != (delegateID == nil) ||
				oldDelegateID != nil && delegateID != nil && *oldDelegateID != *delegateID)
			if state != nil {
				patch.StateID = &state.ID
				patch.State = state
			}
			if delegateUpdated {
				patch.DelegateID = delegateID
			}
			h.patchUpdated(q, patch, user.ID, oldState, oldDelegateID, stateChanged, delegateChanged)
		}

	case "add-to-bundle":
		bundleID, _ := strconv.ParseInt(r.FormValue("bundle_id"), 10, 32)
		if bundleID == 0 {
			break
		}
		var bundle db.Bundle
		err := q.Select(&bundle).
			Where("id = ?", bundleID).
			Where("owner_id = ?", user.ID).
			Scan(q.Ctx)
		if err != nil {
			break
		}
		var maxOrder int
		q.Select((*db.BundlePatch)(nil)).
			ColumnExpr("COALESCE(MAX(?), -1)", bun.Ident("order")).
			Where("bundle_id = ?", bundle.ID).
			Scan(q.Ctx, &maxOrder)
		for i, idStr := range patchIDs {
			patchID, _ := strconv.ParseInt(idStr, 10, 32)
			if patchID == 0 {
				continue
			}
			bp := db.BundlePatch{
				BundleID: bundle.ID,
				PatchID:  int(patchID),
				Order:    maxOrder + int(i) + 1,
			}
			if err := q.Insert(&bp); err != nil {
				serverErrorPage(w, "add patch to bundle", err)
				return
			}
		}

	case "create-bundle":
		name := strings.TrimSpace(r.FormValue("new_bundle"))
		if name == "" {
			break
		}
		bundle := db.Bundle{
			OwnerID:   user.ID,
			ProjectID: project.ID,
			Name:      name,
		}
		if err := q.Insert(&bundle); err != nil {
			break
		}
		for i, idStr := range patchIDs {
			patchID, _ := strconv.ParseInt(idStr, 10, 32)
			if patchID == 0 {
				continue
			}
			bp := db.BundlePatch{
				BundleID: bundle.ID,
				PatchID:  int(patchID),
				Order:    int(i),
			}
			if err := q.Insert(&bp); err != nil {
				serverErrorPage(w, "add patch to bundle", err)
				return
			}
		}
	}

	http.Redirect(w, r, "/project/"+linkname+"/list", http.StatusFound)
}

func (h *webHandler) PatchDetailPage(w http.ResponseWriter, r *http.Request) {
	linkname := urlParam(r, "linkname")
	rawMsgid := urlParam(r, "msgid")
	ctx := r.Context()
	q := db.GetQueries(ctx)
	msgid := "<" + rawMsgid + ">"

	project, err := q.GetProjectByLinkname(linkname)
	if err != nil {
		notFoundPage(w)
		return
	}

	var patch db.Patch
	err = q.Select(&patch).
		Relation("Submitter").Relation("State").Relation("Delegate").
		Where("project_id = ?", project.ID).
		Where("msgid = ?", msgid).
		Scan(q.Ctx)
	if err != nil {
		notFoundPage(w)
		return
	}

	patches := []db.Patch{patch}
	if err = loadWebPatchDetails(q, patches); err != nil {
		serverErrorPage(w, "load patch details", err)
		return
	}
	patch = patches[0]

	var series *db.Series
	if patch.SeriesID != nil {
		var s db.Series
		if q.Select(&s).Where("id = ?", *patch.SeriesID).Scan(q.Ctx) == nil {
			series = &s
		}
	}

	comments, err := q.ListPatchComments(patch.ID)
	if err != nil {
		serverErrorPage(w, "list comments", err)
		return
	}

	var checks []db.Check
	err = q.Select(&checks).
		Where("patch_id = ?", patch.ID).
		OrderExpr("date DESC").
		Scan(q.Ctx)
	if err != nil {
		serverErrorPage(w, "list checks", err)
		return
	}

	var metadata map[string]string
	if series != nil {
		metadata, err = q.GetSeriesMetadata(series.ID)
		if err != nil {
			serverErrorPage(w, "list series metadata", err)
			return
		}
	}

	var seriesPatches []seriesPatchRef
	var cover *db.Cover
	if series != nil {
		sPatches, err := q.ListSeriesPatches(series.ID)
		if err != nil {
			serverErrorPage(w, "list series patches", err)
			return
		}
		for _, sp := range sPatches {
			seriesPatches = append(seriesPatches, seriesPatchRef{
				Name:    sp.Name,
				URL:     patchURL(project.Linkname, sp.Msgid),
				Current: sp.ID == patch.ID,
			})
		}
		if series.CoverLetterID != nil {
			var c db.Cover
			if q.Select(&c).
				Column("id", "msgid", "name").
				Where("id = ?", *series.CoverLetterID).
				Scan(q.Ctx) == nil {
				cover = &c
			}
		}
	}

	var states []db.State
	var delegates []db.User
	canEdit := false
	if q.CanEditPatch(getWebUser(r), &patch) {
		states, err = q.ListStates()
		if err != nil {
			serverErrorPage(w, "list states", err)
			return
		}
		delegates, err = q.ListProjectMaintainers(project.ID)
		if err != nil {
			serverErrorPage(w, "list delegates", err)
			return
		}
		canEdit = true
	}

	var related []db.PatchRef
	if patch.RelatedID != nil {
		var relPatches []db.Patch
		err = q.Select(&relPatches).
			Column("id", "name").
			Where("related_id = ?", *patch.RelatedID).
			Where("id != ?", patch.ID).
			Scan(q.Ctx)
		if err != nil {
			serverErrorPage(w, "list related patches", err)
			return
		}
		for _, rp := range relPatches {
			related = append(related, db.PatchRef{ID: rp.ID, Name: rp.Name})
		}
	}

	var listArchiveURL string
	if project.ListArchiveURLFormat != "" {
		bare := strings.TrimPrefix(strings.TrimSuffix(patch.Msgid, ">"), "<")
		listArchiveURL = strings.ReplaceAll(
			project.ListArchiveURLFormat, "{}", url.PathEscape(bare),
		)
	}

	var prevSeries *db.Series
	var nextSeries []db.Series
	if series != nil {
		if series.PreviousSeriesID != nil {
			var ps db.Series
			if q.Select(&ps).
				Where("id = ?", *series.PreviousSeriesID).
				Scan(q.Ctx) == nil {
				prevSeries = &ps
			}
		}
		nextSeries, err = q.ListNextSeries(series.ID)
		if err != nil {
			serverErrorPage(w, "list next series", err)
			return
		}
	}

	data := patchDetailData{
		PC:             h.projectPageCtx(r, project),
		Project:        *project,
		Patch:          patch,
		Comments:       comments,
		Checks:         checks,
		Series:         series,
		SeriesMetadata: metadata,
		SeriesPatches:  seriesPatches,
		Cover:          cover,
		States:         states,
		Delegates:      delegates,
		CanEdit:        canEdit,
		Related:        related,
		ListArchiveURL: listArchiveURL,
		PreviousSeries: prevSeries,
		NextSeries:     nextSeries,
	}
	patchDetailPage(data).Render(ctx, w)
}

func (h *webHandler) PatchUpdate(w http.ResponseWriter, r *http.Request) {
	if !requireLogin(w, r) {
		return
	}
	ctx := r.Context()
	q := db.GetQueries(ctx)
	linkname := urlParam(r, "linkname")
	rawMsgid := urlParam(r, "msgid")
	msgid := "<" + rawMsgid + ">"

	if !h.validateCSRF(r) {
		http.Redirect(w, r, patchURL(linkname, msgid), http.StatusFound)
		return
	}

	r.ParseForm()

	var patch db.Patch
	err := q.Select(&patch).
		Relation("State").Relation("Project").Relation("Submitter").
		Where("project_id IN (SELECT id FROM project WHERE linkname = ?)", linkname).
		Where("msgid = ?", msgid).
		Scan(q.Ctx)
	if err != nil {
		notFoundPage(w)
		return
	}

	if !q.CanEditPatch(getWebUser(r), &patch) {
		forbiddenPage(w)
		return
	}

	oldState := patch.State
	oldDelegateID := patch.DelegateID

	uq := q.Update(&patch).Where("id = ?", patch.ID)
	newStateID := int(0)
	if stateID, _ := strconv.ParseInt(r.FormValue("state"), 10, 64); stateID > 0 {
		newStateID = int(stateID)
		uq = uq.Set("state_id = ?", newStateID)
	}
	delegateUpdated := false
	var delegateID *int
	if del := r.FormValue("delegate"); del == "" {
		uq = uq.Set("delegate_id = NULL")
		delegateUpdated = true
	} else if id, _ := strconv.Atoi(del); id > 0 {
		uq = uq.Set("delegate_id = ?", id)
		delegateID = &id
		delegateUpdated = true
	}
	uq = uq.Set("archived = ?", r.FormValue("archived") == "true")
	if _, err = uq.Exec(q.Ctx); err != nil {
		serverErrorPage(w, "update patch", err)
		return
	}

	stateChanged := newStateID > 0 && (oldState == nil || oldState.ID != newStateID)
	if stateChanged {
		patch.State = &db.State{}
		if err := q.Select(patch.State).Where("id = ?", newStateID).Scan(ctx); err != nil {
			serverErrorPage(w, "load state", err)
			return
		}
		patch.StateID = &newStateID
	}
	delegateChanged := delegateUpdated && ((oldDelegateID == nil) != (delegateID == nil) ||
		oldDelegateID != nil && delegateID != nil && *oldDelegateID != *delegateID)
	if delegateUpdated {
		patch.DelegateID = delegateID
	}
	h.patchUpdated(q, &patch, getWebUser(r).ID, oldState, oldDelegateID, stateChanged, delegateChanged)

	http.Redirect(w, r, patchURL(linkname, msgid), http.StatusFound)
}

func (h *webHandler) patchUpdated(q *db.Queries, patch *db.Patch, actorID int,
	oldState *db.State, oldDelegateID *int, stateChanged, delegateChanged bool,
) {
	if stateChanged {
		var oldStateID *int
		oldStateName := ""
		if oldState != nil {
			oldStateID = &oldState.ID
			oldStateName = oldState.Name
		}
		q.EnqueueEvent(db.Event{
			Category: "patch-state-changed", ProjectID: patch.ProjectID,
			PatchID: &patch.ID, ActorID: &actorID, Date: time.Now(),
			PreviousStateID: oldStateID, CurrentStateID: patch.StateID,
		})
		go events.PatchStateChanged(context.Background(), h.cfg, h.db,
			patch, actorID, oldStateName, patch.State.Name)
	}
	if delegateChanged {
		q.EnqueueEvent(db.Event{
			Category: "patch-delegated", ProjectID: patch.ProjectID,
			PatchID: &patch.ID, ActorID: &actorID, Date: time.Now(),
			PreviousDelegateID: oldDelegateID, CurrentDelegateID: patch.DelegateID,
		})
	}
}

func (h *webHandler) CommentAddressed(w http.ResponseWriter, r *http.Request) {
	if !requireLogin(w, r) {
		return
	}
	ctx := r.Context()
	q := db.GetQueries(ctx)
	linkname := urlParam(r, "linkname")
	rawMsgid := urlParam(r, "msgid")
	msgid := "<" + rawMsgid + ">"
	commentID, _ := strconv.ParseInt(chi.URLParam(r, "commentID"), 10, 32)

	if !h.validateCSRF(r) {
		http.Redirect(w, r, patchURL(linkname, msgid), http.StatusFound)
		return
	}

	project, err := q.GetProjectByLinkname(linkname)
	if err != nil {
		notFoundPage(w)
		return
	}
	patch, err := q.GetPatchByProjectAndMsgID(project.ID, msgid)
	if err != nil {
		notFoundPage(w)
		return
	}
	var comment db.PatchComment
	if err := q.Select(&comment).
		Where("id = ?", commentID).
		Where("patch_id = ?", patch.ID).
		Scan(ctx); err != nil {
		notFoundPage(w)
		return
	}
	if !q.CanEditPatchComment(getWebUser(r), patch, &comment) {
		forbiddenPage(w)
		return
	}

	addressed := r.FormValue("addressed") == "true"
	_, _ = q.Update((*db.PatchComment)(nil)).
		Set("addressed = ?", addressed).
		Where("id = ?", commentID).
		Where("patch_id = ?", patch.ID).
		Exec(q.Ctx)

	http.Redirect(w, r, patchURL(linkname, msgid)+"#comment-"+strconv.FormatInt(int64(commentID), 10), http.StatusFound)
}

func (h *webHandler) PatchRawPage(w http.ResponseWriter, r *http.Request) {
	linkname := urlParam(r, "linkname")
	rawMsgid := urlParam(r, "msgid")
	ctx := r.Context()
	q := db.GetQueries(ctx)
	msgid := "<" + rawMsgid + ">"

	var patch db.Patch
	err := q.Select(&patch).
		Column("diff", "name").
		Join("JOIN project AS pr ON pr.id = patch.project_id").
		Where("pr.linkname = ?", linkname).
		Where("patch.msgid = ?", msgid).
		Scan(q.Ctx)
	if err != nil || patch.Diff == nil {
		notFoundPage(w)
		return
	}

	w.Header().Set("Content-Type", "text/x-patch; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=%s.diff", mbox.SanitizeFilename(patch.Name)))
	_, _ = w.Write([]byte(*patch.Diff))
}

func (h *webHandler) PatchRedirect(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.GetQueries(ctx)
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
	if err != nil {
		notFoundPage(w)
		return
	}

	var patch struct {
		Msgid     string
		ProjectID int
	}
	err = q.Select((*db.Patch)(nil)).
		Column("msgid", "project_id").
		Where("id = ?", id).
		Scan(q.Ctx, &patch)
	if err != nil {
		notFoundPage(w)
		return
	}

	project, err := q.GetProjectByID(patch.ProjectID)
	if err != nil {
		notFoundPage(w)
		return
	}

	http.Redirect(w, r, patchURL(project.Linkname, patch.Msgid), http.StatusMovedPermanently)
}

func (h *webHandler) PatchMboxByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.GetQueries(ctx)
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
	if err != nil {
		notFoundPage(w)
		return
	}

	patch, err := q.GetPatchByID(int(id))
	if err != nil {
		notFoundPage(w)
		return
	}

	project, err := q.GetProjectByID(patch.ProjectID)
	if err != nil {
		notFoundPage(w)
		return
	}

	h.servePatchMbox(w, *patch, *project)
}

func (h *webHandler) PatchRawByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.GetQueries(ctx)
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
	if err != nil {
		notFoundPage(w)
		return
	}

	var patch db.Patch
	err = q.Select(&patch).
		Column("diff", "name").
		Where("id = ?", id).Scan(q.Ctx)
	if err != nil || patch.Diff == nil {
		notFoundPage(w)
		return
	}

	w.Header().Set("Content-Type", "text/x-patch; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=%s.diff", mbox.SanitizeFilename(patch.Name)))
	_, _ = w.Write([]byte(*patch.Diff))
}

func applySort(sq *bun.SelectQuery, sort string) *bun.SelectQuery {
	desc := false
	field := sort
	if strings.HasPrefix(sort, "-") {
		desc = true
		field = sort[1:]
	}

	colMap := map[string]string{
		"date":      "patch.date",
		"name":      "patch.name",
		"submitter": "patch.submitter_id",
		"delegate":  "patch.delegate_id",
		"state":     "patch.state_id",
	}

	col, ok := colMap[field]
	if !ok {
		col = "date"
		desc = true
	}

	if desc {
		return sq.OrderExpr(col + " DESC")
	}
	return sq.OrderExpr(col + " ASC")
}

func loadWebPatchDetails(q *db.Queries, patches []db.Patch) error {
	if err := q.LoadPatchTags(patches); err != nil {
		return err
	}
	if err := q.LoadPatchCheckCounts(patches); err != nil {
		return err
	}
	return nil
}
