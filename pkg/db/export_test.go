// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package db

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	_ "modernc.org/sqlite"

	"github.com/getpatchwork/patchwork/pkg/config"
)

func exportChecks(t *testing.T, rows string) string {
	t.Helper()
	ctx := context.Background()

	var cfg config.Config
	cfg.Database.URL = "sqlite://:memory:"
	database, err := Open(&cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })

	_, err = database.ExecContext(ctx, `CREATE TABLE patchwork_check (
		id INTEGER PRIMARY KEY, patch_id INTEGER, user_id INTEGER,
		date TEXT, state INTEGER, target_url TEXT, context TEXT,
		description TEXT)`)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO patchwork_check
		(id, patch_id, user_id, date, state, target_url, context, description)
		VALUES `+rows)
	require.NoError(t, err)

	var buf bytes.Buffer
	e := &exporter{db: database, w: &buf, d: sqlitedialect.New(), progress: io.Discard}
	err = e.exportTableRows(ctx, "patchwork_check", "ci_check")
	require.NoError(t, err)
	return buf.String()
}

func TestExportCheckNullFields(t *testing.T) {
	out := exportChecks(t, `(1, 1, 1, '2020-01-01', 1, NULL, 'ci', NULL)`)
	assert.Contains(t, out, `(1, 1, 1, '2020-01-01', 1, '', 'ci', '')`)
}

func TestExportCheckDedupTiedDates(t *testing.T) {
	out := exportChecks(t, `
		(1, 1, 1, '2020-01-01', 1, 'u', 'ci', 'old'),
		(2, 1, 1, '2020-01-02', 1, 'u', 'ci', 'tied'),
		(3, 1, 1, '2020-01-02', 1, 'u', 'ci', 'newest'),
		(4, 1, NULL, '2020-01-02', 1, 'u', 'ci', 'anon'),
		(5, 1, NULL, '2020-01-02', 1, 'u', 'ci', 'anon newest')`)
	assert.NotContains(t, out, `'old'`)
	assert.NotContains(t, out, `'tied'`)
	assert.NotContains(t, out, `'anon'`)
	assert.Contains(t, out, `'newest'`)
	assert.Contains(t, out, `'anon newest'`)
}

func TestExportEvents(t *testing.T) {
	ctx := context.Background()

	var cfg config.Config
	cfg.Database.URL = "sqlite://:memory:"
	database, err := Open(&cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })

	_, err = database.ExecContext(ctx, `CREATE TABLE patchwork_check (
		id INTEGER PRIMARY KEY, patch_id INTEGER, user_id INTEGER,
		date TIMESTAMP, state INTEGER, target_url TEXT, context TEXT,
		description TEXT)`)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO patchwork_check
		(id, patch_id, user_id, date, state, target_url, context, description)
		VALUES
		(1, 1, 1, '2020-03-01 00:00:00', 1, 'u', 'ci', 'old'),
		(2, 1, 1, '2020-03-02 00:00:00', 1, 'u', 'ci', 'new')`)
	require.NoError(t, err)

	_, err = database.ExecContext(ctx, `CREATE TABLE patchwork_event (
		id INTEGER PRIMARY KEY, project_id INTEGER, category TEXT,
		date TIMESTAMP, actor_id INTEGER, patch_id INTEGER,
		series_id INTEGER, cover_id INTEGER,
		previous_state_id INTEGER, current_state_id INTEGER,
		previous_delegate_id INTEGER, current_delegate_id INTEGER,
		previous_relation_id INTEGER, current_relation_id INTEGER,
		created_check_id INTEGER)`)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO patchwork_event
		(id, category, date, created_check_id) VALUES
		(1, 'too-old', '2020-01-01 00:00:00', NULL),
		(2, 'recent', '2020-03-01 00:00:00', NULL),
		(3, 'dup-check', '2020-03-01 00:00:00', 1),
		(4, 'latest-check', '2020-03-02 00:00:00', 2)`)
	require.NoError(t, err)

	cutoff, err := eventCutoff(ctx, database, 30*24*time.Hour)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2020, 2, 1, 0, 0, 0, 0, time.UTC), cutoff.UTC())

	var buf bytes.Buffer
	e := &exporter{db: database, w: &buf, d: sqlitedialect.New(), progress: io.Discard}
	err = e.exportTableRows(ctx, "patchwork_event", "event", cutoff)
	require.NoError(t, err)
	out := buf.String()
	assert.NotContains(t, out, `'too-old'`)
	assert.NotContains(t, out, `'dup-check'`)
	assert.Contains(t, out, `'recent'`)
	assert.Contains(t, out, `'latest-check'`)
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) {
	return 0, errors.New("disk full")
}

func TestExportWriteError(t *testing.T) {
	ctx := context.Background()

	var cfg config.Config
	cfg.Database.URL = "sqlite://:memory:"
	database, err := Open(&cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })

	_, err = database.ExecContext(ctx, `CREATE TABLE django_migrations (id INTEGER)`)
	require.NoError(t, err)

	err = Export(ctx, database, failWriter{}, ExportOptions{})
	require.ErrorContains(t, err, "disk full")
}

func TestExportTimesUTC(t *testing.T) {
	tm := time.Date(2020, 1, 2, 10, 0, 0, 0, time.FixedZone("", 2*3600))
	for _, target := range []string{"mysql", "postgres", "sqlite"} {
		d := resolveDialect(nil, target)
		assert.Contains(t, string(appendValue(nil, tm, d)), "2020-01-02 08:00:00", target)
	}
}
