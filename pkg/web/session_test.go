// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/getpatchwork/patchwork/pkg/config"
	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/db/migrations"
)

func TestAnonymousCSRF(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.URL = "sqlite://" + filepath.Join(t.TempDir(), "test.db")
	database, err := db.Open(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })
	require.NoError(t, migrations.RunMigrations(context.Background(), database))

	router := NewRouter(cfg, database, nil, "test")
	getForm := func(cookie *http.Cookie) (string, *http.Cookie) {
		r := httptest.NewRequest(http.MethodGet, "/user/login", nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.Equal(t, http.StatusOK, w.Code)
		token := regexp.MustCompile(`name="csrftoken" value="([0-9a-f]+)"`).FindStringSubmatch(w.Body.String())
		require.Len(t, token, 2)
		if cookie == nil {
			for _, c := range w.Result().Cookies() {
				if c.Name == "csrftoken" {
					cookie = c
				}
			}
		}
		require.NotNil(t, cookie)
		return token[1], cookie
	}

	first, firstCookie := getForm(nil)
	second, secondCookie := getForm(nil)
	require.NotEqual(t, firstCookie.Value, secondCookie.Value)
	require.NotEqual(t, first, second)

	post := func(cookie *http.Cookie, token string) int {
		form := url.Values{"csrftoken": {token}}
		r := httptest.NewRequest(http.MethodPost, "/user/login", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w.Code
	}
	require.Equal(t, http.StatusOK, post(secondCookie, first))
	require.Equal(t, http.StatusForbidden, post(firstCookie, first))
	noCookie := httptest.NewRequest(http.MethodPost, "/user/login",
		strings.NewReader(url.Values{"csrftoken": {first}}.Encode()))
	noCookie.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, noCookie)
	require.Equal(t, http.StatusOK, w.Code)

	router = NewRouter(cfg, database, nil, "test")
	again, _ := getForm(firstCookie)
	require.Equal(t, first, again)
	require.Equal(t, http.StatusForbidden, post(firstCookie, first))
}

func TestCSRFSecretMigration(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.URL = "sqlite://" + filepath.Join(t.TempDir(), "test.db")
	database, err := db.Open(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })
	ctx := context.Background()
	require.NoError(t, migrations.RunMigrations(ctx, database))
	// Roll back to just before the migration that adds csrf_secret.
	for _, m := range slices.Backward(migrations.ListMigrations(ctx, database)) {
		if m.Num < 5 {
			break
		}
		require.NoError(t, migrations.Rollback(ctx, database))
	}
	require.NoError(t, migrations.RunMigrations(ctx, database))
	NewRouter(cfg, database, nil, "test")
}
