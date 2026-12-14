// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package db

import (
	"time"

	"github.com/uptrace/bun"
)

func (q *Queries) CreateSeries(s *Series) error {
	return q.Insert(s)
}

func (q *Queries) GetSeriesByID(id int) (*Series, error) {
	var s Series
	err := q.Select(&s).
		Where("id = ?", id).
		Scan(q.Ctx)
	return &s, err
}

func (q *Queries) FindSeriesByMsgID(msgid string) (*Series, error) {
	var s Series
	// check patches first
	err := q.Select(&s).
		Where("id = (SELECT series_id FROM patch WHERE msgid = ? AND series_id IS NOT NULL LIMIT 1)", msgid).
		Scan(q.Ctx)
	if err == nil {
		return &s, nil
	}
	// check cover letters
	err = q.Select(&s).
		Where("cover_letter_id = (SELECT id FROM cover WHERE msgid = ? LIMIT 1)", msgid).
		Scan(q.Ctx)
	return &s, err
}

func (q *Queries) FindSeriesByReference(projectID int, msgid string) (*Series, error) {
	var s Series
	err := q.Select(&s).
		Join("JOIN series_reference AS sr ON sr.series_id = series.id").
		Where("sr.project_id = ?", projectID).
		Where("sr.msgid = ?", msgid).
		OrderBy("date", bun.OrderDesc).
		Limit(1).
		Scan(q.Ctx)
	return &s, err
}

func (q *Queries) FindSeriesByMarkers(
	projectID *int, submitterID int,
	version, total int,
	dateMin, dateMax time.Time, number *int,
) (*Series, error) {
	var s Series
	err := q.Select(&s).
		Where("project_id = ?", projectID).
		Where("submitter_id = ?", submitterID).
		Where("version = ?", version).
		Where("total = ?", total).
		Where("date >= ?", dateMin).
		Where("date <= ?", dateMax).
		Where("NOT EXISTS (SELECT 1 FROM patch WHERE series_id = series.id AND number = ?)", number).
		OrderBy("date", bun.OrderDesc).
		Limit(1).
		Scan(q.Ctx)
	return &s, err
}

func (q *Queries) FindSeries(
	projectID int, submitterID int, refs []string, msgid string,
	number int, version, total int,
	date time.Time, delta time.Duration,
) (*Series, error) {
	var s Series

	slotCheck := func(query *bun.SelectQuery) *bun.SelectQuery {
		if number != 0 {
			query = query.Where(
				"NOT EXISTS (SELECT 1 FROM patch WHERE series_id = series.id AND number = ?)",
				number,
			)
		}
		return query
	}
	dateCheck := func(query *bun.SelectQuery) *bun.SelectQuery {
		if !date.IsZero() {
			query = query.
				Where("series.date >= ?", date.Add(-delta)).
				Where("series.date <= ?", date.Add(delta))
		}
		return query
	}

	// tier 1: match by message references
	if len(refs) > 0 {
		refQuery := q.Select(&s).
			Join("JOIN series_reference AS sr ON sr.series_id = series.id").
			Where("sr.msgid IN ?", bun.Tuple(refs)).
			Where("series.project_id = ?", projectID).
			Where("series.version = ?", version).
			Where("series.total = ?", total)
		refQuery = dateCheck(slotCheck(refQuery))
		if msgid != "" {
			refQuery = refQuery.OrderExpr(
				"CASE WHEN sr.msgid = ? THEN 0 ELSE 1 END", msgid,
			)
		}
		refQuery = refQuery.OrderExpr("series.date DESC").Limit(1)
		if err := refQuery.Scan(q.Ctx); err == nil {
			return &s, nil
		}
	}

	// tier 2: match by markers (submitter, version, total, date)
	markerQuery := q.Select(&s).
		Where("project_id = ?", projectID).
		Where("submitter_id = ?", submitterID).
		Where("version = ?", version).
		Where("total = ?", total)
	markerQuery = dateCheck(slotCheck(markerQuery))
	markerQuery = markerQuery.OrderExpr("date DESC").Limit(1)

	err := markerQuery.Scan(q.Ctx)
	return &s, err
}

func (q *Queries) FindPreviousSeriesByName(
	projectID *int, submitterID int, version int,
) ([]Series, error) {
	var series []Series
	err := q.Select(&series).
		Where("project_id = ?", projectID).
		Where("submitter_id = ?", submitterID).
		Where("version = ?", version).
		OrderBy("date", bun.OrderDesc).
		Scan(q.Ctx)
	return series, err
}

func (q *Queries) CreateSeriesReference(projectID, seriesID int, msgid string) error {
	ref := &SeriesReference{
		ProjectID: projectID,
		SeriesID:  seriesID,
		Msgid:     msgid,
	}
	_, err := q.DB.NewInsert().Model(ref).
		On("CONFLICT DO NOTHING").
		Exec(q.Ctx)
	return err
}

func (q *Queries) UpdateSeriesCoverLetter(id int, coverLetterID *int) error {
	_, err := q.Update((*Series)(nil)).
		Set("cover_letter_id = ?", coverLetterID).
		Where("id = ?", id).
		Exec(q.Ctx)
	return err
}

func (q *Queries) UpdateSeriesName(id int, name *string) error {
	_, err := q.Update((*Series)(nil)).
		Set("name = ?", name).
		Where("id = ?", id).
		Exec(q.Ctx)
	return err
}

func (q *Queries) UpdateSeriesPreviousSeries(id int, previousSeriesID *int) error {
	_, err := q.Update((*Series)(nil)).
		Set("previous_series_id = ?", previousSeriesID).
		Where("id = ?", id).
		Exec(q.Ctx)
	return err
}

func (q *Queries) ListSeriesPatches(seriesID int) ([]Patch, error) {
	var patches []Patch
	err := q.Select(&patches).
		Where("series_id = ?", seriesID).
		OrderExpr("number ASC").
		Scan(q.Ctx)
	return patches, err
}

func (q *Queries) GetSeriesMetadata(seriesID int) (map[string]string, error) {
	var rows []SeriesMetadata
	err := q.Select(&rows).
		Where("series_id = ?", seriesID).
		Scan(q.Ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]string, len(rows))
	for _, r := range rows {
		m[r.Key] = r.Value
	}
	return m, err
}

func (q *Queries) ListNextSeries(seriesID int) ([]Series, error) {
	var series []Series
	err := q.Select(&series).
		Where("previous_series_id = ?", seriesID).
		OrderExpr("version ASC").
		Scan(q.Ctx)
	return series, err
}

func (q *Queries) LoadPatchSeries(patches []Patch) error {
	var seriesIDs []int
	for i := range patches {
		if patches[i].SeriesID != nil {
			seriesIDs = append(seriesIDs, *patches[i].SeriesID)
		}
	}
	byID := make(map[int]*Series)
	if len(seriesIDs) > 0 {
		var series []Series
		if err := q.Select(&series).
			Where("id IN ?", bun.Tuple(seriesIDs)).
			Scan(q.Ctx); err != nil {
			return err
		}
		for i := range series {
			byID[series[i].ID] = &series[i]
		}
	}
	for i := range patches {
		if patches[i].SeriesID != nil {
			if s, ok := byID[*patches[i].SeriesID]; ok {
				patches[i].SeriesList = []SeriesRef{
					{ID: s.ID, Name: s.Name, Date: s.Date, Version: s.Version},
				}
			}
		}
		if patches[i].SeriesList == nil {
			patches[i].SeriesList = []SeriesRef{}
		}
	}
	return nil
}

func (q *Queries) LoadCoverSeries(covers []Cover) error {
	if len(covers) == 0 {
		return nil
	}
	coverIDs := make([]int, len(covers))
	for i := range covers {
		coverIDs[i] = covers[i].ID
	}

	var series []Series
	if err := q.Select(&series).
		Where("cover_letter_id IN ?", bun.Tuple(coverIDs)).
		Scan(q.Ctx); err != nil {
		return err
	}

	byCover := make(map[int]*Series)
	for i := range series {
		if series[i].CoverLetterID != nil {
			byCover[*series[i].CoverLetterID] = &series[i]
		}
	}
	for i := range covers {
		if s, ok := byCover[covers[i].ID]; ok {
			covers[i].SeriesList = []SeriesRef{
				{ID: s.ID, Name: s.Name, Date: s.Date, Version: s.Version},
			}
		}
		if covers[i].SeriesList == nil {
			covers[i].SeriesList = []SeriesRef{}
		}
	}
	return nil
}

func (q *Queries) AddSeriesDependencies(fromSeriesID, toSeriesID int) error {
	_, err := q.DB.NewInsert().Model(&SeriesDependencies{
		FromSeriesID: fromSeriesID,
		ToSeriesID:   toSeriesID,
	}).On("CONFLICT DO NOTHING").
		ExcludeColumn("id").
		Exec(q.Ctx)
	return err
}
