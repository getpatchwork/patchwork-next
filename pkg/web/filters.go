// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package web

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/uptrace/bun"

	"github.com/getpatchwork/patchwork/pkg/db"
)

func applyWebFilters(ctx context.Context, database bun.IDB, q *bun.SelectQuery, params url.Values, basePath string) (*bun.SelectQuery, []appliedFilter) {
	var filters []appliedFilter

	if v := params.Get("q"); v != "" {
		q = q.Where("patch.name LIKE ?", "%"+v+"%")
		filters = append(filters, appliedFilter{
			Label:     "Search",
			Value:     v,
			RemoveURL: removeParam(basePath, params, "q"),
		})
	}

	state := params.Get("state")
	if state == "" {
		state = "*"
	}
	switch state {
	case "*":
		q = q.Where("state_id IN (SELECT id FROM state WHERE action_required = ?)", true)
		filters = append(filters, appliedFilter{
			Label:     "State",
			Value:     "Action required",
			RemoveURL: removeParam(basePath, params, "state"),
		})
	case "all":
		// no filter
		break
	default:
		name := state
		if id, err := strconv.Atoi(state); err == nil {
			q = q.Where("state_id = ?", id)
			database.NewSelect().Model((*db.State)(nil)).Column("name").
				Where("id = ?", id).Scan(ctx, &name)
		} else {
			q = q.Where("state_id IN (SELECT id FROM state WHERE slug = ?)", state)
			database.NewSelect().Model((*db.State)(nil)).Column("name").
				Where("slug = ?", state).Scan(ctx, &name)
		}
		filters = append(filters, appliedFilter{
			Label:     "State",
			Value:     name,
			RemoveURL: removeParam(basePath, params, "state"),
		})
	}

	archive := params.Get("archive")
	switch archive {
	case "true":
		q = q.Where("archived = ?", true)
		filters = append(filters, appliedFilter{
			Label:     "Archive",
			Value:     "Archived",
			RemoveURL: removeParam(basePath, params, "archive"),
		})
	case "both":
		// no filter
		filters = append(filters, appliedFilter{
			Label:     "Archive",
			Value:     "Both",
			RemoveURL: removeParam(basePath, params, "archive"),
		})
	default:
		q = q.Where("archived = ?", false)
	}

	if v := params.Get("submitter"); v != "" {
		if id, err := strconv.Atoi(v); err == nil {
			q = q.Where("submitter_id = ?", id)
		} else {
			q = q.Where("submitter_id IN (SELECT id FROM person WHERE email = ? OR name LIKE ?)", v, "%"+v+"%")
		}
		filters = append(filters, appliedFilter{
			Label:     "Submitter",
			Value:     v,
			RemoveURL: removeParam(basePath, params, "submitter"),
		})
	}

	if v := params.Get("delegate"); v != "" {
		if id, err := strconv.Atoi(v); err == nil {
			q = q.Where("delegate_id = ?", id)
		} else {
			q = q.Where(`delegate_id IN (SELECT id FROM auth_user WHERE username = ?)`, v)
		}
		filters = append(filters, appliedFilter{
			Label:     "Delegate",
			Value:     v,
			RemoveURL: removeParam(basePath, params, "delegate"),
		})
	}

	if v := params.Get("series"); v != "" {
		if id, err := strconv.Atoi(v); err == nil {
			q = q.Where("series_id = ?", id)
			filters = append(filters, appliedFilter{
				Label:     "Series",
				Value:     fmt.Sprintf("#%d", id),
				RemoveURL: removeParam(basePath, params, "series"),
			})
		}
	}

	return q, filters
}

func removeParam(basePath string, params url.Values, key string) string {
	cp := cleanPatchListParams(params)
	cp.Del(key)
	cp.Del("page")
	if len(cp) == 0 {
		return basePath
	}
	return basePath + "?" + cp.Encode()
}

func cleanPatchListParams(params url.Values) url.Values {
	clean := url.Values{}
	for key, values := range params {
		for _, value := range values {
			if value != "" && (key != "state" || value != "*") {
				clean.Add(key, value)
			}
		}
	}
	return clean
}
