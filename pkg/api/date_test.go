// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/getpatchwork/patchwork/pkg/db"
)

func TestResponseDatesUTC(t *testing.T) {
	date := time.Date(2020, 1, 2, 10, 0, 0, 0, time.FixedZone("", 2*3600))
	patch := db.Patch{
		ID: 1, Date: date,
		SeriesList: []db.SeriesRef{{ID: 1, Date: date}},
	}
	event := db.Event{
		Date:   date,
		Patch:  &patch,
		Series: &db.Series{ID: 1, Date: date},
	}

	data, err := json.Marshal(struct {
		Patch PatchListResponse
		Event EventResponse
	}{patchToListResponse(&patch, ""), eventToResponse(&event, "")})
	require.NoError(t, err)

	var out struct {
		Patch struct {
			Date   string
			Series []struct{ Date string }
		}
		Event struct {
			Date    string
			Payload struct {
				Patch  struct{ Date string }
				Series struct{ Date string }
			}
		}
	}
	require.NoError(t, json.Unmarshal(data, &out))
	for _, d := range []string{
		out.Patch.Date, out.Patch.Series[0].Date, out.Event.Date,
		out.Event.Payload.Patch.Date, out.Event.Payload.Series.Date,
	} {
		assert.Equal(t, "2020-01-02T08:00:00Z", d)
	}
}
