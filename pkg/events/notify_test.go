// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package events

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/emersion/go-message/mail"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/getpatchwork/patchwork/pkg/config"
	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/db/migrations"
)

func TestPatchStateChangedURL(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{}
	cfg.Database.URL = "sqlite://" + filepath.Join(t.TempDir(), "test.db")
	cfg.Http.BaseURL = "https://pw.example.com/"
	cfg.SMTP.From = "pw@example.com"
	cfg.SMTP.Directory = filepath.Join(t.TempDir(), "outbox")
	database, err := db.Open(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })
	require.NoError(t, migrations.RunMigrations(ctx, database))

	var userID int
	err = database.NewRaw(`INSERT INTO auth_user (username, email, password, is_admin,
		is_active, date_joined, first_name, last_name, send_email, items_per_page, show_ids)
		VALUES ('dev', 'dev@example.com', '', false, true, CURRENT_TIMESTAMP, '', '',
		true, 0, false) RETURNING id`).Scan(ctx, &userID)
	require.NoError(t, err)

	patch := &db.Patch{
		Msgid:     "<20200101.1-a/b@example.com>",
		Name:      "[1/1] foo",
		Project:   &db.Project{Linkname: "test", Name: "Test", SendNotifications: true},
		Submitter: &db.Person{Email: "dev@example.com", UserID: &userID},
	}
	PatchStateChanged(ctx, cfg, database, patch, userID+1, "New", "Accepted")

	msgs, err := os.ReadDir(filepath.Join(cfg.SMTP.Directory, "new"))
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	f, err := os.Open(filepath.Join(cfg.SMTP.Directory, "new", msgs[0].Name()))
	require.NoError(t, err)
	defer f.Close()
	r, err := mail.CreateReader(f)
	require.NoError(t, err)
	p, err := r.NextPart()
	require.NoError(t, err)
	body, err := io.ReadAll(p.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body),
		"https://pw.example.com/project/test/patch/20200101.1-a%2Fb@example.com\n")
}
