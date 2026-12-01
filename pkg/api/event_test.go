// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEventActor(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	userID := s.insertUser(t, "actor", "actor@test")
	patchID := s.insertPatch(t, projID, "<evact@test>", "p")
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id, actor_id)
		VALUES (?, 'patch-state-changed', datetime('now'), ?, ?)`,
		projID, patchID, userID)

	items := getList(t, s, "/api/1.4/events")
	require.Len(t, items, 1)
	assertNested(t, items[0], "actor", "id")
}

func TestEventActorNull(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<evan@test>", "p")
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id)
		VALUES (?, 'patch-created', datetime('now'), ?)`, projID, patchID)

	items := getList(t, s, "/api/1.4/events")
	assert.Nil(t, items[0]["actor"], "actor should be null")
}

func TestEventCreate405(t *testing.T) {
	s := newTestServer(t)
	resp := s.authRequest(t, "POST", "/api/1.4/events", "", map[string]string{"category": "x"})
	assert.Equal(t, 405, resp.StatusCode)
}

func TestEventPayload(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<evp@test>", "event patch")
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id)
		VALUES (?, 'patch-created', datetime('now'), ?)`, projID, patchID)

	items := getList(t, s, "/api/1.4/events")
	require.Len(t, items, 1)
	assertField(t, items[0], "payload")
	payload, ok := items[0]["payload"].(map[string]any)
	require.True(t, ok, "payload is not an object")
	patch, ok := payload["patch"].(map[string]any)
	require.True(t, ok, "payload.patch is not an object")
	assert.Equal(t, "event patch", patch["name"])
}

func TestEventsFilterActor(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	userID := s.insertUser(t, "efa", "efa@test")
	patchID := s.insertPatch(t, projID, "<efa@test>", "p")
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id, actor_id)
		VALUES (?, 'patch-state-changed', datetime('now'), ?, ?)`,
		projID, patchID, userID)

	items := getList(t, s, fmt.Sprintf("/api/1.4/events/?actor=%d", userID))
	assert.Len(t, items, 1)
	items = getList(t, s, "/api/1.4/events/?actor=99999")
	assert.Len(t, items, 0)
}

func TestEventsFilterCategory(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<efc@test>", "p")
	s.exec(t, `
		INSERT INTO event (project_id, category, date, patch_id)
		VALUES (?, 'patch-created', datetime('now'), ?)
	`, projID, patchID)
	s.exec(t, `
		INSERT INTO event (project_id, category, date, series_id)
		VALUES (?, 'series-created', datetime('now'), NULL)
	`, projID)

	items := getList(t, s, "/api/1.4/events/?category=patch-created")
	assert.Len(t, items, 1)
	items = getList(t, s, "/api/1.4/events/?category=nonexistent")
	assert.Len(t, items, 0)
}

func TestEventsFilterPatch(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	p1 := s.insertPatch(t, projID, "<efpa1@test>", "p1")
	s.insertPatch(t, projID, "<efpa2@test>", "p2")
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id)
		VALUES (?, 'patch-created', datetime('now'), ?)`, projID, p1)

	items := getList(t, s, fmt.Sprintf("/api/1.4/events/?patch=%d", p1))
	assert.Len(t, items, 1)
}

func TestEventsFilterProject(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<efp@test>", "p")
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id)
		VALUES (?, 'patch-created', datetime('now'), ?)`, projID, patchID)

	items := getList(t, s, fmt.Sprintf("/api/1.4/events/?project=%d", projID))
	assert.Len(t, items, 1)
	items = getList(t, s, "/api/1.4/events/?project=99999")
	assert.Len(t, items, 0)
}

func TestEventsFilterSeries(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	personID := s.insertPerson(t, "efs@test", "EFS")
	seriesID := s.insertSeries(t, projID, personID, "s")
	s.exec(t, `INSERT INTO event (project_id, category, date, series_id)
		VALUES (?, 'series-created', datetime('now'), ?)`, projID, seriesID)

	items := getList(t, s, fmt.Sprintf("/api/1.4/events/?series=%d", seriesID))
	assert.Len(t, items, 1)
}

func TestEventsListEmpty(t *testing.T) {
	s := newTestServer(t)
	items := getList(t, s, "/api/1.4/events")
	assert.Len(t, items, 0)
}

func TestEventsOrderAscending(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.exec(t, `INSERT INTO event (project_id, category, date)
		VALUES (?, 'series-created', datetime('now', '-1 hour'))`, projID)
	s.exec(t, `INSERT INTO event (project_id, category, date)
		VALUES (?, 'patch-created', datetime('now'))`, projID)

	items := getList(t, s, "/api/1.4/events/?order=date")
	require.Len(t, items, 2)
	assert.Equal(t, "series-created", items[0]["category"], "ascending order should show oldest first")
}

func TestEventsOrderByDate(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.exec(t, `INSERT INTO event (project_id, category, date)
		VALUES (?, 'series-created', datetime('now', '-1 hour'))`, projID)
	s.exec(t, `INSERT INTO event (project_id, category, date)
		VALUES (?, 'patch-created', datetime('now'))`, projID)

	items := getList(t, s, "/api/1.4/events")
	require.Len(t, items, 2)
	assert.Equal(t, "patch-created", items[0]["category"], "default order should be newest first")
}

func TestEventsWithData(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<ev@test>", "event patch")
	s.exec(t, `
		INSERT INTO event (project_id, category, date, patch_id)
		VALUES (?, 'patch-created', datetime('now'), ?)
	`, projID, patchID)

	items := getList(t, s, "/api/1.4/events")
	require.Len(t, items, 1)
	ev := items[0]
	assertField(t, ev, "id")
	assertField(t, ev, "category")
	assertField(t, ev, "date")
	assertNested(t, ev, "project", "id")
	assert.Equal(t, "patch-created", ev["category"])
}

func TestEventCheckPayload(t *testing.T) {
	s := newTestServer(t)
	projectID := s.insertProject(t)
	patchID := s.insertPatch(t, projectID, "<check@test>", "checked patch")
	userID := s.insertUser(t, "checker", "checker@test")
	var checkID int
	err := s.db.NewRaw(`INSERT INTO ci_check (patch_id, user_id, date, state, target_url, context, description)
		VALUES (?, ?, datetime('now'), 1, '', 'test', '') RETURNING id`, patchID, userID).
		Scan(context.Background(), &checkID)
	require.NoError(t, err)
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id, created_check_id)
		VALUES (?, 'check-created', datetime('now'), ?, ?)`, projectID, patchID, checkID)

	items := getList(t, s, "/api/1.4/events?category=check-created")
	require.Len(t, items, 1)
	assertNested(t, items[0], "payload", "patch")
	payload := items[0]["payload"].(map[string]any)
	patch := payload["patch"].(map[string]any)
	assert.Equal(t, s.URL+fmt.Sprintf("/api/1.4/patches/%d", patchID), patch["url"])
	assert.Equal(t, s.URL+"/project/test-project/patch/check@test", patch["web_url"])
	assert.Equal(t, s.URL+fmt.Sprintf("/api/1.4/patches/%d/mbox", patchID), patch["mbox"])
	assertNested(t, items[0], "payload", "check")
	check := payload["check"].(map[string]any)
	assert.Equal(t, s.URL+fmt.Sprintf("/api/1.4/patches/%d/checks/%d", patchID, checkID), check["url"])
	assert.Equal(t, "success", check["state"])
	assertNested(t, check, "user", "id")
}

func TestEventDelegatePayload(t *testing.T) {
	s := newTestServer(t)
	projectID := s.insertProject(t)
	patchID := s.insertPatch(t, projectID, "<delegate@test>", "delegated patch")
	oldID := s.insertUser(t, "old", "old@test")
	newID := s.insertUser(t, "new", "new@test")
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id, previous_delegate_id, current_delegate_id)
		VALUES (?, 'patch-delegated', datetime('now'), ?, ?, ?)`, projectID, patchID, oldID, newID)
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id, previous_delegate_id)
		VALUES (?, 'patch-delegated', datetime('now', '-1 minute'), ?, ?)`, projectID, patchID, oldID)

	items := getList(t, s, "/api/1.4/events?category=patch-delegated")
	require.Len(t, items, 2)
	assertNested(t, items[0], "payload", "previous_delegate")
	assertNested(t, items[0], "payload", "current_delegate")
	payload := items[0]["payload"].(map[string]any)
	previous := payload["previous_delegate"].(map[string]any)
	current := payload["current_delegate"].(map[string]any)
	assert.Equal(t, float64(oldID), previous["id"])
	assert.Equal(t, float64(newID), current["id"])
	cleared := items[1]["payload"].(map[string]any)
	assert.Nil(t, cleared["current_delegate"])
}

func TestEventEmbeddedLinks(t *testing.T) {
	s := newTestServer(t)
	projectID := s.insertProject(t)
	patchID := s.insertPatch(t, projectID, "<links@test>", "patch")
	coverID := s.insertCover(t, projectID, "<cover@test>", "cover")
	personID := s.insertPerson(t, "series@test", "Series")
	seriesID := s.insertSeries(t, projectID, personID, "series")
	commentID := s.insertComment(t, patchID, "<comment@test>")
	s.exec(t, `INSERT INTO event (project_id, category, date, patch_id, series_id, cover_id, patch_comment_id)
		VALUES (?, 'patch-comment-created', datetime('now'), ?, ?, ?, ?)`,
		projectID, patchID, seriesID, coverID, commentID)

	items := getList(t, s, "/api/1.4/events")
	require.Len(t, items, 1)
	assertNested(t, items[0], "payload", "cover")
	payload := items[0]["payload"].(map[string]any)
	cover := payload["cover"].(map[string]any)
	assert.Equal(t, s.URL+fmt.Sprintf("/api/1.4/covers/%d/mbox", coverID), cover["mbox"])
	assert.Equal(t, s.URL+"/project/test-project/cover/cover@test", cover["web_url"])
	assertNested(t, items[0], "payload", "series")
	series := payload["series"].(map[string]any)
	assert.Equal(t, s.URL+fmt.Sprintf("/api/1.4/series/%d/mbox", seriesID), series["mbox"])
	assert.Equal(t, fmt.Sprintf("%s/project/test-project/list?series=%d", s.URL, seriesID), series["web_url"])
	assertNested(t, items[0], "payload", "comment")
	comment := payload["comment"].(map[string]any)
	assert.Equal(t, s.URL+fmt.Sprintf("/api/1.4/patches/%d/comments/%d", patchID, commentID), comment["url"])
	assert.Equal(t, fmt.Sprintf("%s/project/test-project/patch/links@test#comment-%d", s.URL, commentID), comment["web_url"])
}

func TestEventCoverCommentLinks(t *testing.T) {
	s := newTestServer(t)
	projectID := s.insertProject(t)
	coverID := s.insertCover(t, projectID, "<cover-comment@test>", "cover")
	personID := s.insertPerson(t, "reviewer@test", "Reviewer")
	var commentID int
	err := s.db.NewRaw(`INSERT INTO cover_comment (msgid, date, headers, submitter_id, cover_id)
		VALUES ('<review@test>', datetime('now'), '', ?, ?) RETURNING id`, personID, coverID).
		Scan(context.Background(), &commentID)
	require.NoError(t, err)
	s.exec(t, `INSERT INTO event (project_id, category, date, cover_id, cover_comment_id)
		VALUES (?, 'cover-comment-created', datetime('now'), ?, ?)`, projectID, coverID, commentID)

	items := getList(t, s, "/api/1.4/events")
	require.Len(t, items, 1)
	assertNested(t, items[0], "payload", "comment")
	comment := items[0]["payload"].(map[string]any)["comment"].(map[string]any)
	assert.Equal(t, s.URL+fmt.Sprintf("/api/1.4/covers/%d/comments/%d", coverID, commentID), comment["url"])
	assert.Equal(t, fmt.Sprintf("%s/project/test-project/cover/cover-comment@test#comment-%d", s.URL, commentID), comment["web_url"])
}
