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

func TestPatchListFiltersUsePublicValues(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.URL = "sqlite://" + filepath.Join(t.TempDir(), "test.db")
	cfg.Http.WebPageSize = 10
	cfg.Http.WebPageMax = 10
	database, err := db.Open(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })
	ctx := context.Background()
	require.NoError(t, migrations.RunMigrations(ctx, database))
	q := db.New(ctx, database)
	project := db.Project{Linkname: "test", Name: "Test", Listid: "test", Listemail: "test@test"}
	require.NoError(t, q.Insert(&project))
	personName := "Submitter"
	person := db.Person{Email: "submitter+test@example.com", Name: &personName}
	require.NoError(t, q.Insert(&person))
	delegate := db.User{Username: "reviewer-name", Email: "reviewer@test", DateJoined: time.Now(), IsActive: true}
	require.NoError(t, q.Insert(&delegate))
	require.NoError(t, q.Insert(&db.ProjectMaintainer{ProjectID: project.ID, UserID: delegate.ID}))
	var state db.State
	require.NoError(t, q.Select(&state).Where("slug = ?", "accepted").Scan(ctx))
	patch := db.Patch{
		Msgid: "<filtered@test>", Date: time.Now(), Name: "filtered patch",
		ProjectID: project.ID, SubmitterID: person.ID, StateID: &state.ID, DelegateID: &delegate.ID,
	}
	require.NoError(t, q.Insert(&patch))

	h := &webHandler{cfg: cfg, db: database, csrfKey: []byte("test")}
	router := chi.NewRouter()
	router.Use(db.Middleware(database, nil))
	router.Get("/project/{linkname}/list", h.PatchList)
	request := func(params url.Values) string {
		r := httptest.NewRequest(http.MethodGet, "/project/test/list?"+params.Encode(), nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.Equal(t, http.StatusOK, w.Code)
		return w.Body.String()
	}

	body := request(url.Values{"state": {state.Slug}, "delegate": {delegate.Username}, "submitter": {person.Email}})
	require.Contains(t, body, "filtered patch")
	require.Contains(t, body, `<option value="">Action required</option>`)
	require.Contains(t, body, `value="accepted" selected`)
	require.Contains(t, body, `value="reviewer-name" selected`)
	require.Contains(t, body, "?submitter="+url.QueryEscape(person.Email))
	require.Contains(t, body, "?delegate="+url.QueryEscape(delegate.Username))

	for key, id := range map[string]int{"state": state.ID, "delegate": delegate.ID, "submitter": person.ID} {
		body = request(url.Values{"state": {"all"}, key: {fmt.Sprint(id)}})
		require.Contains(t, body, "filtered patch", key)
	}
	body = request(url.Values{"state": {fmt.Sprint(state.ID)}, "delegate": {fmt.Sprint(delegate.ID)}})
	require.Contains(t, body, `value="accepted" selected`)

	numericState := db.State{Name: "Numeric", Slug: fmt.Sprint(state.ID), Ordering: 1000}
	require.NoError(t, q.Insert(&numericState))
	numericDelegate := db.User{Username: fmt.Sprint(delegate.ID), Email: "numeric@test", DateJoined: time.Now(), IsActive: true}
	require.NoError(t, q.Insert(&numericDelegate))
	numericPerson := db.Person{Email: fmt.Sprint(person.ID)}
	require.NoError(t, q.Insert(&numericPerson))
	numericPatch := db.Patch{
		Msgid: "<numeric@test>", Date: time.Now(), Name: "numeric patch",
		ProjectID: project.ID, SubmitterID: numericPerson.ID, StateID: &numericState.ID, DelegateID: &numericDelegate.ID,
	}
	require.NoError(t, q.Insert(&numericPatch))
	for key, value := range map[string]string{"state": numericState.Slug, "delegate": numericDelegate.Username, "submitter": numericPerson.Email} {
		body = request(url.Values{"state": {"all"}, key: {value}})
		require.Contains(t, body, "filtered patch", key)
		require.NotContains(t, body, "numeric patch", key)
	}

	r := httptest.NewRequest(http.MethodGet, "/project/test/list?state=all&order=name&q=&delegate=&submitter=&archive=", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	require.Equal(t, http.StatusFound, w.Code)
	require.Equal(t, "/project/test/list?order=name&state=all", w.Header().Get("Location"))
	r = httptest.NewRequest(http.MethodGet, "/project/test/list?state=&order=name", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, r)
	require.Equal(t, http.StatusFound, w.Code)
	require.Equal(t, "/project/test/list?order=name", w.Header().Get("Location"))
	r = httptest.NewRequest(http.MethodGet, "/project/test/list?state=%2A&order=name", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, r)
	require.Equal(t, http.StatusFound, w.Code)
	require.Equal(t, "/project/test/list?order=name", w.Header().Get("Location"))
	body = request(url.Values{"state": {"all"}, "order": {"name"}})
	require.Contains(t, body, `/project/test/list?order=delegate&amp;state=all`)
	require.NotContains(t, body, `delegate=&amp;`)
	cfg.Http.WebPageSize = 1
	body = request(url.Values{"state": {"all"}, "order": {"name"}})
	require.Contains(t, body, `?order=name&amp;page=2&amp;state=all`)
	require.Equal(t, "/project/test/list?state=all", removeParam("/project/test/list", url.Values{
		"state": {"all"}, "delegate": {"", "reviewer-name"}, "q": {""}, "page": {"2"},
	}, "delegate"))
}

type patchEventBus struct {
	events []db.Event
}

func (b *patchEventBus) Enqueue(e *db.Event) {
	b.events = append(b.events, *e)
}

func TestPatchUpdatesEnqueueEvents(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.URL = "sqlite://" + filepath.Join(t.TempDir(), "test.db")
	database, err := db.Open(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })
	ctx := context.Background()
	require.NoError(t, migrations.RunMigrations(ctx, database))
	q := db.New(ctx, database)
	actor := db.User{Username: "actor", Email: "actor@test", DateJoined: time.Now(), IsActive: true}
	require.NoError(t, q.Insert(&actor))
	other := db.User{Username: "other", Email: "other@test", DateJoined: time.Now(), IsActive: true}
	require.NoError(t, q.Insert(&other))
	project := db.Project{Linkname: "test", Name: "Test", Listid: "test", Listemail: "test@test"}
	require.NoError(t, q.Insert(&project))
	person := db.Person{Email: "submitter@test"}
	require.NoError(t, q.Insert(&person))
	var oldState db.State
	require.NoError(t, q.Select(&oldState).Where("slug = ?", "new").Scan(ctx))
	var newState db.State
	require.NoError(t, q.Select(&newState).Where("slug = ?", "accepted").Scan(ctx))
	patches := []db.Patch{
		{Msgid: "<detail@test>", Name: "detail", DelegateID: &actor.ID},
		{Msgid: "<bulk@test>", Name: "bulk", DelegateID: &actor.ID},
		{Msgid: "<excluded@test>", Name: "excluded"},
	}
	for i := range patches {
		patches[i].Date = time.Now()
		patches[i].SubmitterID = person.ID
		patches[i].ProjectID = project.ID
		patches[i].StateID = &oldState.ID
		require.NoError(t, q.Insert(&patches[i]))
	}

	bus := &patchEventBus{}
	h := &webHandler{cfg: cfg, db: database, csrfKey: []byte("test")}
	router := chi.NewRouter()
	router.Use(db.Middleware(database, bus))
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), webUserKey, &actor)))
		})
	})
	router.Post("/project/{linkname}/patch/{msgid}", h.PatchUpdate)
	router.Post("/project/{linkname}/list", h.PatchListAction)
	post := func(path string, form url.Values) {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		csrfCookie := &http.Cookie{Name: "csrftoken", Value: strings.Repeat("a", 64)}
		r.AddCookie(csrfCookie)
		form.Set("csrftoken", h.csrfToken(r))
		r = httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		r.AddCookie(csrfCookie)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.Equal(t, http.StatusFound, w.Code)
	}

	post("/project/test/patch/detail@test", url.Values{
		"state": {fmt.Sprint(oldState.ID)}, "delegate": {fmt.Sprint(actor.ID)},
	})
	require.Empty(t, bus.events)
	post("/project/test/patch/detail@test", url.Values{
		"state": {fmt.Sprint(newState.ID)}, "delegate": {fmt.Sprint(other.ID)},
	})
	post("/project/test/list", url.Values{
		"action": {"update"}, "patch_id": {fmt.Sprint(patches[1].ID), fmt.Sprint(patches[2].ID)},
		"change_state": {fmt.Sprint(newState.ID)}, "change_delegate": {"clear"},
	})

	require.Len(t, bus.events, 4)
	for i, patchID := range []int{patches[0].ID, patches[1].ID} {
		stateEvent := bus.events[2*i]
		require.Equal(t, "patch-state-changed", stateEvent.Category)
		require.Equal(t, patchID, *stateEvent.PatchID)
		require.Equal(t, actor.ID, *stateEvent.ActorID)
		require.Equal(t, oldState.ID, *stateEvent.PreviousStateID)
		require.Equal(t, newState.ID, *stateEvent.CurrentStateID)
		delegateEvent := bus.events[2*i+1]
		require.Equal(t, "patch-delegated", delegateEvent.Category)
		require.Equal(t, patchID, *delegateEvent.PatchID)
		require.Equal(t, actor.ID, *delegateEvent.PreviousDelegateID)
		if i == 0 {
			require.Equal(t, other.ID, *delegateEvent.CurrentDelegateID)
		} else {
			require.Nil(t, delegateEvent.CurrentDelegateID)
		}
	}
	var unchanged db.Patch
	require.NoError(t, q.Select(&unchanged).Where("id = ?", patches[2].ID).Scan(ctx))
	require.Equal(t, oldState.ID, *unchanged.StateID)
}
