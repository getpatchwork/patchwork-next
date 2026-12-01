// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/getpatchwork/patchwork/pkg/config"
	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/db/migrations"
)

func TestPatchListActionDelegate(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.URL = "sqlite://" + filepath.Join(t.TempDir(), "test.db")
	database, err := db.Open(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })
	ctx := context.Background()
	require.NoError(t, migrations.RunMigrations(ctx, database))
	q := db.New(ctx, database)
	delegate := db.User{Username: "delegate", Email: "delegate@test", DateJoined: time.Now(), IsActive: true}
	require.NoError(t, q.Insert(&delegate))
	project := db.Project{Linkname: "test", Name: "Test", Listid: "test", Listemail: "test@test"}
	require.NoError(t, q.Insert(&project))
	person := db.Person{Email: "other@test"}
	require.NoError(t, q.Insert(&person))
	assigned := db.Patch{
		Msgid: "<assigned@test>", Date: time.Now(), SubmitterID: person.ID,
		ProjectID: project.ID, Name: "assigned", DelegateID: &delegate.ID,
	}
	require.NoError(t, q.Insert(&assigned))
	unassigned := db.Patch{
		Msgid: "<unassigned@test>", Date: time.Now(), SubmitterID: person.ID,
		ProjectID: project.ID, Name: "unassigned",
	}
	require.NoError(t, q.Insert(&unassigned))

	h := &webHandler{cfg: cfg, db: database, csrfKey: []byte("test")}
	router := chi.NewRouter()
	router.Use(db.Middleware(database, nil))
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), webUserKey, &delegate)))
		})
	})
	router.Post("/project/{linkname}/list/action", h.PatchListAction)
	form := url.Values{
		"action":         {"update"},
		"patch_id":       {fmt.Sprint(assigned.ID), fmt.Sprint(unassigned.ID)},
		"change_archive": {"true"},
	}
	r := httptest.NewRequest(http.MethodPost, "/project/test/list/action", nil)
	csrfCookie := &http.Cookie{Name: "csrftoken", Value: strings.Repeat("a", 64)}
	r.AddCookie(csrfCookie)
	form.Set("csrftoken", h.csrfToken(r))
	r = httptest.NewRequest(http.MethodPost, "/project/test/list/action", strings.NewReader(form.Encode()))
	r.AddCookie(csrfCookie)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	require.Equal(t, http.StatusFound, w.Code)

	var archived bool
	require.NoError(t, database.NewRaw("SELECT archived FROM patch WHERE id = ?", assigned.ID).Scan(ctx, &archived))
	require.True(t, archived)
	require.NoError(t, database.NewRaw("SELECT archived FROM patch WHERE id = ?", unassigned.ID).Scan(ctx, &archived))
	require.False(t, archived)
}
