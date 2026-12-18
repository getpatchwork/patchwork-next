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

func TestCheckCreateInvalidPatch(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	userID := s.insertUser(t, "cip", "cip@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "POST",
		"/api/1.4/patches/99999/checks", token,
		map[string]string{"state": "success", "context": "ci"})
	assert.Equal(t, 404, resp.StatusCode)
}

func TestCheckCreateMissingState(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<cms@test>", "p")
	userID := s.insertUser(t, "cms", "cms@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "POST",
		fmt.Sprintf("/api/1.4/patches/%d/checks", patchID), token,
		map[string]string{"context": "ci"})
	assert.Equal(t, 422, resp.StatusCode)
}

func TestCheckCreateNonMaintainer(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<cnm@test>", "p")
	userID := s.insertUser(t, "cnm", "cnm@test")
	token := s.insertToken(t, userID)

	resp := s.authRequest(t, "POST",
		fmt.Sprintf("/api/1.4/patches/%d/checks", patchID), token,
		map[string]string{"state": "success", "context": "ci"})
	assert.Equal(t, 403, resp.StatusCode)
}

func TestCheckDetail(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<cdet@test>", "p")
	userID := s.insertUser(t, "ci2", "ci2@test")
	var checkID int
	s.db.NewRaw(`INSERT INTO ci_check
		(patch_id, user_id, date, state, target_url, context, description)
		VALUES (?, ?, datetime('now'), 1, 'http://ci/2', 'ci', 'ok')
		RETURNING id`, patchID, userID).Scan(context.Background(), &checkID)

	c := getOne(t, s, fmt.Sprintf("/api/1.4/patches/%d/checks/%d", patchID, checkID))
	assertField(t, c, "id")
	assertField(t, c, "context")
}

func TestCheckInvalidPatch(t *testing.T) {
	s := newTestServer(t)
	resp := s.get(t, "/api/1.4/patches/99999/checks")
	var items []map[string]any
	decodeJSON(t, resp, &items)
	assert.Len(t, items, 0)
}

func TestCheckList(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<cl@test>", "p")
	userID := s.insertUser(t, "cibot", "ci@test")
	s.exec(t, `INSERT INTO ci_check
		(patch_id, user_id, date, state, target_url, context, description)
		VALUES (?, ?, datetime('now'), 1, 'http://ci/1', 'ci/build', 'Build passed')`,
		patchID, userID)

	items := getList(t, s, fmt.Sprintf("/api/1.4/patches/%d/checks", patchID))
	require.Len(t, items, 1)
	c := items[0]
	assertValue(t, c, "state", "success")
	assertValue(t, c, "target_url", "http://ci/1")
	assertValue(t, c, "context", "ci/build")
	assertValue(t, c, "description", "Build passed")
	assertField(t, c, "id")
	assertField(t, c, "date")
	assertField(t, c, "url")
	assertNested(t, c, "user", "id")
}

func TestCheckListFilters(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<clf@test>", "p")
	botID := s.insertUser(t, "bot", "bot@test")
	otherID := s.insertUser(t, "other", "other@test")
	s.exec(t, `INSERT INTO ci_check
		(patch_id, user_id, date, state, target_url, context, description)
		VALUES (?, ?, '2020-01-01 00:00:00', 1, '', 'build', ''),
		(?, ?, '2020-01-03 00:00:00', 3, '', 'test', ''),
		(?, ?, '2020-01-03 00:00:00', 1, '', 'build', '')`,
		patchID, botID, patchID, botID, patchID, otherID)

	base := fmt.Sprintf("/api/1.4/patches/%d/checks?", patchID)
	for query, n := range map[string]int{
		"context=build":                      2,
		"context=nope":                       0,
		"state=fail":                         1,
		"user=bot":                           2,
		fmt.Sprintf("user=%d", otherID):      1,
		"since=2020-01-02":                   2,
		"before=2020-01-02":                  1,
		"context=build&user=other":           1,
		"before=2020-01-01T01:00:00%2B02:00": 0,
		"before=2020-01-01T03:00:00%2B02:00": 1,
		"since=2020-01-02T21:00:00-02:00":    2,
		"since=2020-01-03T01:00:00":          0,
	} {
		t.Run(query, func(t *testing.T) {
			assert.Len(t, getList(t, s, base+query), n)
		})
	}

	resp := s.get(t, base+"state=bogus")
	assert.Equal(t, 422, resp.StatusCode)
	resp = s.get(t, base+"since=yesterday")
	assert.Equal(t, 422, resp.StatusCode)
}

func TestCheckListEmpty(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<chk@test>", "p")

	items := getList(t, s, fmt.Sprintf("/api/1.4/patches/%d/checks", patchID))
	assert.Len(t, items, 0)
}

func TestCheckStateString(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<css@test>", "p")
	userID := s.insertUser(t, "css", "css@test")
	s.exec(t, `INSERT INTO ci_check
		(patch_id, user_id, date, state, target_url, context, description)
		VALUES (?, ?, datetime('now'), 1, '', 'ci', '')`, patchID, userID)

	items := getList(t, s, fmt.Sprintf("/api/1.4/patches/%d/checks", patchID))
	require.Len(t, items, 1)
	assert.Equal(t, "success", items[0]["state"])
}

func TestCheckDelete405(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<cud@test>", "p")

	resp := s.authRequest(t, "DELETE",
		fmt.Sprintf("/api/1.4/patches/%d/checks/1", patchID), "", nil)
	assert.Equal(t, 405, resp.StatusCode)
}

func TestCreateCheckAnonymous(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<chk-anon@test>", "p")

	resp := s.authRequest(t, "POST",
		fmt.Sprintf("/api/1.4/patches/%d/checks", patchID), "",
		map[string]string{"state": "success", "context": "ci"})
	assert.Equal(t, 401, resp.StatusCode)
}

func TestCreateCheckInvalidState(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<chk-bad@test>", "p")
	userID := s.insertUser(t, "ci2", "ci2@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "POST",
		fmt.Sprintf("/api/1.4/patches/%d/checks", patchID), token,
		map[string]string{"state": "invalid"})
	assert.Equal(t, 422, resp.StatusCode)
}

func TestCreateCheckMaintainer(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<chk-ok@test>", "p")
	userID := s.insertUser(t, "ci", "ci@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "POST",
		fmt.Sprintf("/api/1.4/patches/%d/checks", patchID), token,
		map[string]string{
			"state":       "success",
			"target_url":  "http://ci.example.com/1",
			"context":     "ci/build",
			"description": "Build passed",
		})
	require.Equal(t, 201, resp.StatusCode)

	var result map[string]any
	decodeJSON(t, resp, &result)
	assertField(t, result, "id")
	assertField(t, result, "date")
	assert.Equal(t, "ci/build", result["context"])
}

func TestCreateCheckTargetURL(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<chk-url@test>", "p")
	userID := s.insertUser(t, "ci", "ci@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	for targetURL, status := range map[string]int{
		"":                        201,
		"http://ci.example.com/1": 201,
		"/relative":               422,
		"http://bad host/":        422,
	} {
		resp := s.authRequest(t, "POST",
			fmt.Sprintf("/api/1.4/patches/%d/checks", patchID), token,
			map[string]string{"state": "success", "context": "ci", "target_url": targetURL})
		resp.Body.Close()
		assert.Equal(t, status, resp.StatusCode, targetURL)
	}
}

func TestPatchCombinedCheck(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<combo@test>", "p")
	userID := s.insertUser(t, "cc", "cc@test")
	s.exec(t, `INSERT INTO ci_check
		(patch_id, user_id, date, state, target_url, context, description)
		VALUES (?, ?, datetime('now'), 1, '', 'ci/build', '')`, patchID, userID)
	s.exec(t, `INSERT INTO ci_check
		(patch_id, user_id, date, state, target_url, context, description)
		VALUES (?, ?, datetime('now'), 2, '', 'ci/lint', '')`, patchID, userID)

	p := getOne(t, s, fmt.Sprintf("/api/1.4/patches/%d", patchID))
	assert.Equal(t, "warning", p["check"])
}
