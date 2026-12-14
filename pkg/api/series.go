// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/uptrace/bun"

	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/log"
)

func registerSeriesRoutes(api huma.API, h *handler, prefix string, mw huma.Middlewares) {
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: prefix + "/series",
		OperationID: fmt.Sprintf("list-series-v%s", prefix[5:]),
		Middlewares: mw,
	}, h.ListSeries)
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: prefix + "/series/{id}",
		OperationID: fmt.Sprintf("get-series-v%s", prefix[5:]),
		Middlewares: mw,
	}, h.LetSeries)
	huma.Register(api, huma.Operation{
		Method: http.MethodPatch, Path: prefix + "/series/{id}",
		OperationID: fmt.Sprintf("update-series-v%s", prefix[5:]),
		Security:    authRequired,
		Middlewares: mw,
	}, h.UpdateSeries)
}

type ListSeriesInput struct {
	PageParams
	SearchParams
	Project       string    `query:"project" doc:"Project ID or linkname"`
	Submitter     []string  `query:"submitter,explode" doc:"Submitter IDs or emails"`
	Since         DateParam `query:"since" doc:"Earliest date"`
	Before        DateParam `query:"before" doc:"Latest date"`
	MetadataKey   string    `query:"metadata_key" doc:"Metadata key filter"`
	MetadataValue string    `query:"metadata_value" doc:"Metadata value filter"`
}

type ListSeriesOutput struct {
	Link string           `header:"Link" doc:"Pagination links"`
	Body []SeriesResponse `json:"body"`
}

func (h *handler) ListSeries(
	ctx context.Context, input *ListSeriesInput,
) (*ListSeriesOutput, error) {
	base := h.apiBase(ctx)

	q := db.GetQueries(ctx)
	sq := q.Select((*db.Series)(nil))
	sq = applySeriesFilters(sq, input)

	total, err := sq.Count(ctx)
	if err != nil {
		log.Errorf("count series: %v", err)
		return nil, huma.Error500InternalServerError("Internal error.")
	}

	offset, perPage := input.offsetPage(h.cfg)

	var series []db.Series
	order := input.orderExpr("series", "series.id DESC", "id", "date", "name")
	if err := defaultSeriesRelations(sq.Model(&series)).
		OrderExpr(order).Offset(offset).Limit(perPage).Scan(ctx); err != nil {
		log.Errorf("list series: %v", err)
		return nil, huma.Error500InternalServerError("Internal error.")
	}

	loadSeriesDetail(ctx, q, base, series)

	resp := &ListSeriesOutput{
		Link: buildLinkHeader(ctx, input.Page, perPage, total),
		Body: make([]SeriesResponse, len(series)),
	}
	for i := range series {
		resp.Body[i] = seriesToResponse(&series[i], base)
	}
	return resp, nil
}

type GetSeriesInput struct {
	ID int `path:"id" doc:"Series ID"`
}

type GetSeriesOutput struct {
	Body SeriesResponse
}

func (h *handler) LetSeries(
	ctx context.Context, input *GetSeriesInput,
) (*GetSeriesOutput, error) {
	base := h.apiBase(ctx)

	q := db.GetQueries(ctx)

	var s db.Series
	if err := defaultSeriesRelations(q.Select(&s)).
		Where("series.id = ?", input.ID).Scan(ctx); err != nil {
		return nil, huma.Error404NotFound("Not found.")
	}

	series := []db.Series{s}
	loadSeriesDetail(ctx, q, base, series)

	return &GetSeriesOutput{
		Body: seriesToResponse(&series[0], base),
	}, nil
}

type UpdateSeriesInput struct {
	ID   int              `path:"id" doc:"Series ID"`
	Body SeriesUpdateBody `json:"body"`
}

func (h *handler) UpdateSeries(
	ctx context.Context, input *UpdateSeriesInput,
) (*GetSeriesOutput, error) {
	user, err := h.requireUser(ctx)
	if err != nil {
		return nil, err
	}

	q := db.GetQueries(ctx)
	base := h.apiBase(ctx)

	var s db.Series
	if err := q.Select(&s).
		Where("id = ?", input.ID).Scan(ctx); err != nil {
		return nil, huma.Error404NotFound("Not found.")
	}

	if s.ProjectID != nil && !q.IsMaintainer(user, *s.ProjectID) {
		return nil, ForbiddenErr
	}

	body := &input.Body

	if body.Version != nil {
		if _, err := q.Update(&s).
			Set("version = ?", *body.Version).
			Where("id = ?", input.ID).Exec(ctx); err != nil {
			return nil, huma.Error400BadRequest("Update failed.")
		}
		s.Version = *body.Version
	}

	if body.Metadata != nil {
		if _, err := q.Delete((*db.SeriesMetadata)(nil)).
			Where("series_id = ?", input.ID).Exec(ctx); err != nil {
			return nil, huma.Error400BadRequest("Update failed.")
		}
		for k, v := range *body.Metadata {
			meta := db.SeriesMetadata{SeriesID: input.ID, Key: k, Value: v}
			if err := q.Insert(&meta); err != nil {
				return nil, huma.Error400BadRequest("Update failed.")
			}
		}
	}

	// Re-fetch with relations after update.
	if err := defaultSeriesRelations(q.Select(&s)).
		Where("series.id = ?", input.ID).Scan(ctx); err != nil {
		return nil, huma.Error404NotFound("Not found.")
	}

	series := []db.Series{s}
	loadSeriesDetail(ctx, q, base, series)

	return &GetSeriesOutput{
		Body: seriesToResponse(&series[0], base),
	}, nil
}

func applySeriesFilters(q *bun.SelectQuery, input *ListSeriesInput) *bun.SelectQuery {
	if input.Project != "" {
		if id, err := strconv.Atoi(input.Project); err == nil {
			q = q.Where("series.project_id = ?", id)
		} else {
			q = q.Where("series.project_id IN (SELECT id FROM project WHERE linkname = ?)", input.Project)
		}
	}
	q = whereIDOrName(q, "series.submitter_id",
		"SELECT id FROM person WHERE email IN (?0)", input.Submitter)
	if !input.Since.IsZero() {
		q = q.Where("series.date >= ?", input.Since.Time)
	}
	if !input.Before.IsZero() {
		q = q.Where("series.date < ?", input.Before.Time)
	}
	if input.MetadataKey != "" {
		q = q.Where("series.id IN (SELECT series_id FROM series_metadata WHERE key = ?)", input.MetadataKey)
	}
	if input.MetadataValue != "" {
		q = q.Where("series.id IN (SELECT series_id FROM series_metadata WHERE value = ?)", input.MetadataValue)
	}
	if input.Q != "" {
		q = q.Where("series.name LIKE ?", "%"+input.Q+"%")
	}
	return q
}

func seriesToResponse(s *db.Series, base string) SeriesResponse {
	r := SeriesResponse{
		ID:            s.ID,
		URL:           fmt.Sprintf("%s/series/%d", base, s.ID),
		Name:          s.Name,
		Date:          s.Date.UTC(),
		Version:       s.Version,
		Total:         s.Total,
		ReceivedTotal: s.ReceivedTotal,
		ReceivedAll:   s.ReceivedAll,
		Mbox:          fmt.Sprintf("%s/series/%d/mbox", base, s.ID),
		Patches:       make([]PatchEmbedded, len(s.Patches)),
		Dependencies:  s.Dependencies,
		Dependents:    s.Dependents,
	}
	if s.Project != nil {
		r.Project = projectToEmbedded(s.Project, base)
		r.WebURL = strp(seriesWebURL(base, s.Project.Linkname, s.ID))
	}
	if s.Submitter != nil {
		r.Submitter = personToEmbedded(s.Submitter, base)
	}
	if s.CoverLetter != nil {
		c := coverToEmbedded(s.CoverLetter, s.Project, base)
		r.CoverLetter = &c
	}
	for i := range s.Patches {
		r.Patches[i] = patchToEmbedded(&s.Patches[i], s.Project, base)
	}
	if r.Dependencies == nil {
		r.Dependencies = []string{}
	}
	if r.Dependents == nil {
		r.Dependents = []string{}
	}
	meta := s.Metadata
	if meta == nil {
		meta = map[string]string{}
	}
	r.Metadata = &meta
	return r
}

func seriesToEmbedded(s *db.SeriesRef, project *db.Project, base string) SeriesEmbedded {
	e := SeriesEmbedded{
		ID:      s.ID,
		URL:     fmt.Sprintf("%s/series/%d", base, s.ID),
		Name:    s.Name,
		Date:    s.Date.UTC().Format(time.RFC3339),
		Version: s.Version,
		Mbox:    fmt.Sprintf("%s/series/%d/mbox", base, s.ID),
	}
	if project != nil {
		e.WebURL = strp(seriesWebURL(base, project.Linkname, s.ID))
	}
	return e
}

func seriesWebURL(base, linkname string, id int) string {
	return fmt.Sprintf("%s/project/%s/list?series=%d",
		webBase(base), url.PathEscape(linkname), id)
}

func patchToEmbedded(p *db.Patch, project *db.Project, base string) PatchEmbedded {
	e := PatchEmbedded{
		ID:    p.ID,
		URL:   fmt.Sprintf("%s/patches/%d", base, p.ID),
		Msgid: p.Msgid,
		Date:  p.Date.UTC().Format(time.RFC3339),
		Name:  p.Name,
		Mbox:  fmt.Sprintf("%s/patches/%d/mbox", base, p.ID),
	}
	if project != nil {
		e.WebURL = strp(webMailURL(base, project.Linkname, "patch", p.Msgid))
	}
	archiveURL := listArchiveURL(project, p.Msgid)
	if archiveURL != "" {
		e.ListArchiveURL = &archiveURL
	}
	return e
}

func coverToEmbedded(c *db.Cover, project *db.Project, base string) CoverEmbedded {
	e := CoverEmbedded{
		ID:    c.ID,
		URL:   fmt.Sprintf("%s/covers/%d", base, c.ID),
		Msgid: c.Msgid,
		Date:  c.Date.UTC().Format(time.RFC3339),
		Name:  c.Name,
		Mbox:  fmt.Sprintf("%s/covers/%d/mbox", base, c.ID),
	}
	if project != nil {
		e.WebURL = strp(webMailURL(base, project.Linkname, "cover", c.Msgid))
	}
	archiveURL := listArchiveURL(project, c.Msgid)
	if archiveURL != "" {
		e.ListArchiveURL = &archiveURL
	}
	return e
}

func defaultSeriesRelations(q *bun.SelectQuery) *bun.SelectQuery {
	return q.
		Relation("Submitter").
		Relation("Project").
		Relation("SeriesMetadata").
		Relation("SeriesDependencies").
		Relation("SeriesDependants").
		Relation("NextSeries").
		Relation("CoverLetter", db.WithColumns("id", "msgid", "date", "name")).
		Relation("Patches", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("id", "msgid", "date", "name", "series_id").
				OrderExpr("number ASC")
		})
}
