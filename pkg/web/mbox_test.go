// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/getpatchwork/patchwork/pkg/config"
	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/db/migrations"
)

func TestPrivateBundleMbox(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.URL = "sqlite://" + filepath.Join(t.TempDir(), "test.db")
	database, err := db.Open(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })
	require.NoError(t, migrations.RunMigrations(context.Background(), database))

	ctx := context.Background()
	_, err = database.NewRaw(`INSERT INTO auth_user (username, email, password, is_admin,
		is_active, date_joined, first_name, last_name, send_email, items_per_page, show_ids)
		VALUES ('owner', 'owner@test', '', false, true, CURRENT_TIMESTAMP, '', '', false, 0, false),
		('other', 'other@test', '', false, true, CURRENT_TIMESTAMP, '', '', false, 0, false)`).Exec(ctx)
	require.NoError(t, err)
	_, err = database.NewRaw(`INSERT INTO project (linkname, name, listid, listemail, subject_match,
		web_url, scm_url, webscm_url, list_archive_url, list_archive_url_format,
		commit_url_format, send_notifications, use_tags, show_dependencies, auto_supersede)
		VALUES ('test', 'Test', 'test', 'test@example.com', '', '', '', '', '', '', '',
		false, false, false, false)`).Exec(ctx)
	require.NoError(t, err)
	_, err = database.NewRaw(`INSERT INTO bundle (owner_id, project_id, name, public)
		VALUES ((SELECT id FROM auth_user WHERE username = 'owner'), 1, 'private', false)`).Exec(ctx)
	require.NoError(t, err)

	var ownerID, otherID int
	require.NoError(t, database.NewRaw(`SELECT id FROM auth_user WHERE username = 'owner'`).Scan(ctx, &ownerID))
	require.NoError(t, database.NewRaw(`SELECT id FROM auth_user WHERE username = 'other'`).Scan(ctx, &otherID))
	ownerSession, err := db.New(ctx, database).CreateSession(ownerID)
	require.NoError(t, err)
	otherSession, err := db.New(ctx, database).CreateSession(otherID)
	require.NoError(t, err)

	router := NewRouter(cfg, database, nil, "test")
	for _, tc := range []struct {
		name, session string
		status        int
	}{
		{"owner", ownerSession, http.StatusOK},
		{"other user", otherSession, http.StatusNotFound},
		{"anonymous", "", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/bundle/owner/private/mbox", nil)
			if tc.session != "" {
				r.AddCookie(&http.Cookie{Name: "sessionid", Value: tc.session})
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			require.Equal(t, tc.status, w.Code)
		})
	}
}
