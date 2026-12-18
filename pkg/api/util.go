// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/emersion/go-message/mail"
	"github.com/uptrace/bun"

	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/log"
)

func strp(s string) *string { return &s }
func boolp(b bool) *bool    { return &b }

func userToEmbedded(u *db.User, base string) UserEmbedded {
	return UserEmbedded{
		ID:        u.ID,
		URL:       fmt.Sprintf("%s/users/%d", base, u.ID),
		Username:  u.Username,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Email:     u.Email,
	}
}

func personToEmbedded(p *db.Person, base string) PersonEmbedded {
	name := ""
	if p.Name != nil {
		name = *p.Name
	}
	return PersonEmbedded{
		ID:    p.ID,
		URL:   fmt.Sprintf("%s/people/%d", base, p.ID),
		Name:  name,
		Email: p.Email,
	}
}

// Fills JSON-related fields of Series. Requires relevant relation fields to be loaded
// (Patches, SeriesMetadata, SeriesDependencies, SeriesDependents, NextSeries).
func loadSeriesDetail(ctx context.Context, q *db.Queries, base string, series []db.Series) {
	for i := range series {
		s := &series[i]

		s.ReceivedTotal = int(len(s.Patches))
		s.ReceivedAll = len(s.Patches) >= s.Total

		s.Metadata = make(map[string]string)
		for _, r := range s.SeriesMetadata {
			s.Metadata[r.Key] = r.Value
		}

		s.Dependencies = make([]string, len(s.SeriesDependencies))
		for j, d := range s.SeriesDependencies {
			s.Dependencies[j] = fmt.Sprintf("%s/series/%d", base, d.ID)
		}

		s.Dependents = make([]string, len(s.SeriesDependants))
		for j, d := range s.SeriesDependants {
			s.Dependents[j] = fmt.Sprintf("%s/series/%d", base, d.ID)
		}

		if s.PreviousSeriesID != nil {
			u := fmt.Sprintf("%s/series/%d", base, *s.PreviousSeriesID)
			s.PreviousSeries = &u
		}

		s.NextSeriesLinks = make([]string, len(s.NextSeries))
		for j, ns := range s.NextSeries {
			s.NextSeriesLinks[j] = fmt.Sprintf("%s/series/%d", base, ns.ID)
		}
	}
}

func setCheckURLs(base string, patchID int, checks []db.Check) {
	for i := range checks {
		checks[i].URL = fmt.Sprintf("%s/patches/%d/checks/%d", base, patchID, checks[i].ID)
	}
}

func populateCommentURLs(base string, patchID int, comments []db.PatchComment) {
	for i := range comments {
		comments[i].URL = fmt.Sprintf("%s/patches/%d/comments/%d",
			base, patchID, comments[i].ID)
		comments[i].Subject = parseSubjectFromHeaders(comments[i].Headers)
	}
}

func populateCoverCommentURLs(base string, coverID int, comments []db.CoverComment) {
	for i := range comments {
		comments[i].URL = fmt.Sprintf("%s/covers/%d/comments/%d",
			base, coverID, comments[i].ID)
		comments[i].Subject = parseSubjectFromHeaders(comments[i].Headers)
	}
}

func parseHeadersMap(raw string) map[string]string {
	m := make(map[string]string)
	var currentKey, currentVal string
	for _, line := range strings.Split(raw, "\n") {
		if line == "" {
			continue
		}
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') {
			currentVal += "\n" + line
		} else {
			if currentKey != "" {
				m[currentKey] = currentVal
			}
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				currentKey = strings.TrimSpace(parts[0])
				currentVal = strings.TrimSpace(parts[1])
			} else {
				currentKey = ""
				currentVal = ""
			}
		}
	}
	if currentKey != "" {
		m[currentKey] = currentVal
	}
	return m
}

func parseSubjectFromHeaders(headers string) string {
	if headers == "" {
		return ""
	}
	raw := strings.ReplaceAll(headers, "\n", "\r\n")
	if !strings.HasSuffix(raw, "\r\n\r\n") {
		raw += "\r\n"
	}
	m, err := mail.CreateReader(strings.NewReader(raw))
	if err != nil {
		return ""
	}
	subject, _ := m.Header.Subject()
	return subject
}

func listArchiveURL(project *db.Project, msgid string) string {
	if project == nil || project.ListArchiveURLFormat == "" {
		return ""
	}
	bare := strings.TrimPrefix(strings.TrimSuffix(msgid, ">"), "<")
	return strings.ReplaceAll(project.ListArchiveURLFormat, "{}", url.PathEscape(bare))
}

func webBase(base string) string {
	return base[:strings.LastIndex(base, "/api/")]
}

func webMailURL(base, linkname, kind, msgid string) string {
	bare := strings.TrimPrefix(strings.TrimSuffix(msgid, ">"), "<")
	return fmt.Sprintf("%s/project/%s/%s/%s", webBase(base), url.PathEscape(linkname), kind, url.PathEscape(bare))
}

func updateRelated(
	ctx context.Context, database bun.IDB,
	user *db.User, patch *db.Patch, relatedIDs []int,
) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if len(relatedIDs) == 0 {
		if patch.RelatedID != nil {
			oldRelID := *patch.RelatedID
			if _, err := tx.NewUpdate().Model((*db.Patch)(nil)).
				Set("related_id = NULL").
				Where("id = ?", patch.ID).
				Exec(ctx); err != nil {
				return err
			}
			patch.RelatedID = nil

			remaining, err := tx.NewSelect().Model((*db.Patch)(nil)).
				Where("related_id = ?", oldRelID).
				Count(ctx)
			if err != nil {
				log.Errorf("count remaining related: %v", err)
			}
			if remaining < 2 {
				if _, err := tx.NewUpdate().Model((*db.Patch)(nil)).
					Set("related_id = NULL").
					Where("related_id = ?", oldRelID).
					Exec(ctx); err != nil {
					return err
				}
				if _, err := tx.NewDelete().Model((*db.PatchRelation)(nil)).
					Where("id = ?", oldRelID).
					Exec(ctx); err != nil {
					return err
				}
			}
		}
		return tx.Commit()
	}

	for _, pid := range relatedIDs {
		var p db.Patch
		if err := tx.NewSelect().Model(&p).
			Where("id = ?", pid).Column("id", "project_id", "related_id").
			Scan(ctx); err != nil {
			return fmt.Errorf("patch %d not found", pid)
		}
		if !db.GetQueries(ctx).IsMaintainer(user, p.ProjectID) {
			return fmt.Errorf("forbidden")
		}
		if p.RelatedID != nil && patch.RelatedID != nil && *p.RelatedID != *patch.RelatedID {
			return fmt.Errorf("conflict")
		}
		if p.RelatedID != nil && patch.RelatedID == nil {
			if _, err := tx.NewUpdate().Model((*db.Patch)(nil)).
				Set("related_id = ?", *p.RelatedID).
				Where("id = ?", patch.ID).
				Exec(ctx); err != nil {
				return err
			}
			patch.RelatedID = p.RelatedID
		}
	}

	if patch.RelatedID == nil {
		var relID int
		if err := tx.QueryRowContext(
			ctx,
			"INSERT INTO patch_relation DEFAULT VALUES RETURNING id",
		).Scan(&relID); err != nil {
			return err
		}
		patch.RelatedID = &relID
		if _, err := tx.NewUpdate().Model((*db.Patch)(nil)).
			Set("related_id = ?", relID).
			Where("id = ?", patch.ID).
			Exec(ctx); err != nil {
			return err
		}
	}

	for _, pid := range relatedIDs {
		if _, err := tx.NewUpdate().Model((*db.Patch)(nil)).
			Set("related_id = ?", *patch.RelatedID).
			Where("id = ?", pid).
			Exec(ctx); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func buildLinkHeader(ctx context.Context, page int, perPage, total int64) string {
	lastPage := (total + perPage - 1) / perPage
	if lastPage < 1 {
		lastPage = 1
	}
	r := getRequest(ctx)
	query := r.URL.Query()
	query.Set("per_page", strconv.FormatInt(perPage, 10))
	linkURL := func(p int64) string {
		query.Set("page", strconv.FormatInt(p, 10))
		return r.URL.Path + "?" + query.Encode()
	}
	// pwclient only finds the next page when it comes first
	link := ""
	if int64(page) < lastPage {
		link = fmt.Sprintf("<%s>; rel=\"next\", ", linkURL(int64(page+1)))
	}
	if page > 1 {
		link += fmt.Sprintf("<%s>; rel=\"prev\", ", linkURL(int64(page-1)))
	}
	link += fmt.Sprintf("<%s>; rel=\"first\", <%s>; rel=\"last\"", linkURL(1), linkURL(lastPage))
	return link
}

// whereIDOrName restricts col to any of values. Each value is either a
// numeric ID or a name that sub resolves to IDs. sub is a sub-select
// that refers to the list of names as ?0.
func whereIDOrName(q *bun.SelectQuery, col, sub string, values []string) *bun.SelectQuery {
	if len(values) == 0 {
		return q
	}
	var ids []int
	var names []string
	for _, v := range values {
		if id, err := strconv.Atoi(v); err == nil {
			ids = append(ids, id)
		} else {
			names = append(names, v)
		}
	}
	return q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
		if len(ids) > 0 {
			q = q.WhereOr(col+" IN (?)", bun.List(ids))
		}
		if len(names) > 0 {
			q = q.WhereOr(col+" IN ("+sub+")", bun.List(names))
		}
		return q
	})
}
