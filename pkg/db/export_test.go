// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package db

import (
	"bytes"
	"context"
	"testing"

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
	err = exportTableRows(ctx, database, &buf, "patchwork_check", "ci_check", sqlitedialect.New())
	require.NoError(t, err)
	return buf.String()
}

func TestExportCheckNullFields(t *testing.T) {
	out := exportChecks(t, `(1, 1, 1, '2020-01-01', 1, NULL, 'ci', NULL)`)
	assert.Contains(t, out, `(1, 1, 1, '2020-01-01', 1, '', 'ci', '')`)
}
