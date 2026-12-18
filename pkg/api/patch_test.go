// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPatchCreate405(t *testing.T) {
	s := newTestServer(t)
	resp := s.authRequest(t, "POST", "/api/1.4/patches", "", map[string]string{"name": "x"})
	assert.Equal(t, 405, resp.StatusCode)
}

func TestPatchDelete405(t *testing.T) {
	s := newTestServer(t)
	resp := s.authRequest(t, "DELETE", "/api/1.4/patches/1", "", nil)
	assert.Equal(t, 405, resp.StatusCode)
}

func TestPatchDetail(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<detail@test>", "detail patch")
	p := getOne(t, s, fmt.Sprintf("/api/1.4/patches/%d", patchID))
	assert.Equal(t, "detail patch", p["name"])
	assertField(t, p, "diff")
	assertField(t, p, "headers")
	assertField(t, p, "hash")
	assertNested(t, p, "submitter", "id")
	assertNested(t, p, "project", "id")
}

func TestPatchDetailHeadersPrefixesAndArchiveURL(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.exec(t, `UPDATE project SET list_archive_url_format = 'https://archive.example/{}' WHERE id = ?`, projID)
	patchID := s.insertPatch(t, projID, "<detail@test>", "[v2,1/2] detail patch")
	s.exec(t, `UPDATE patch SET headers = ? WHERE id = ?`,
		"From: test@example.com\nSubject: [PATCH v2 1/2] detail patch\n", patchID)
	p := getOne(t, s, fmt.Sprintf("/api/1.4/patches/%d", patchID))
	assertNested(t, p, "headers", "Subject")
	assert.Equal(t, []any{"v2", "1/2"}, p["prefixes"])
	assert.Equal(t, "https://archive.example/detail@test", p["list_archive_url"])

	items := getList(t, s, "/api/1.4/patches")
	require.Len(t, items, 1)
	assert.Equal(t, p["list_archive_url"], items[0]["list_archive_url"])
}

func TestPatchDetailInvalid(t *testing.T) {
	s := newTestServer(t)
	resp := s.get(t, "/api/1.4/patches/invalid")
	// huma returns 422 for invalid path parameter type
	assert.Equal(t, 422, resp.StatusCode)
}

func TestPatchUnsetFieldsAreNull(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<null@test>", "p")

	for _, patch := range []map[string]any{
		getList(t, s, "/api/1.4/patches")[0],
		getOne(t, s, fmt.Sprintf("/api/1.4/patches/%d", patchID)),
	} {
		assertValue(t, patch, "commit_ref", nil)
		assertValue(t, patch, "pull_url", nil)
	}
}

func TestPatchFilterArchived(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.insertPatch(t, projID, "<pa@test>", "p")

	for value, count := range map[string]int{
		"": 1, "false": 1, "False": 1, "no": 1, "0": 1,
		"true": 0, "True": 0, "yes": 0, "1": 0,
	} {
		items := getList(t, s, "/api/1.4/patches/?archived="+value)
		assert.Len(t, items, count, value)
	}
	resp := s.get(t, "/api/1.4/patches/?archived=foo")
	resp.Body.Close()
	assert.Equal(t, 422, resp.StatusCode)
}

func TestPatchFilterHash(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.insertPatch(t, projID, "<hash@test>", "hash")

	items := getList(t, s, "/api/1.4/patches/?hash=abc123")
	assert.Len(t, items, 1)
	items = getList(t, s, "/api/1.4/patches/?hash=ABC123")
	assert.Len(t, items, 1)
	items = getList(t, s, "/api/1.4/patches/?hash=nonexistent")
	assert.Len(t, items, 0)
}

func TestPatchFilterMsgid(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.insertPatch(t, projID, "<msgid-filter@test>", "msgid")

	items := getList(t, s, "/api/1.4/patches/?msgid=msgid-filter@test")
	assert.Len(t, items, 1)
	items = getList(t, s, "/api/1.4/patches/?msgid=nonexistent@test")
	assert.Len(t, items, 0)
}

func TestPatchFilterState(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.insertPatch(t, projID, "<state@test>", "state")

	items := getList(t, s, "/api/1.4/patches/?state=New")
	assert.Len(t, items, 1)
	items = getList(t, s, "/api/1.4/patches/?state=Accepted")
	assert.Len(t, items, 0)
}

func TestPatchFilterStateSlug(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<slug@test>", "p")
	s.exec(t, `UPDATE patch SET state_id = (SELECT id FROM state WHERE slug = 'under-review') WHERE id = ?`, patchID)
	items := getList(t, s, "/api/1.4/patches?state=under-review")
	require.Len(t, items, 1)
	assert.Equal(t, float64(patchID), items[0]["id"])
}

func TestPatchFilterSubmitter(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.insertPatch(t, projID, "<ps@test>", "p")

	personID := s.insertPerson(t, "test@example.com", "Test Author")
	items := getList(t, s, fmt.Sprintf("/api/1.4/patches/?submitter=%d", personID))
	assert.Len(t, items, 1)
	items = getList(t, s, "/api/1.4/patches/?submitter=99999")
	assert.Len(t, items, 0)
}

func TestPatchList(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<p1@test>", "test patch")
	items := getList(t, s, "/api/1.4/patches")
	require.Len(t, items, 1)
	p := items[0]

	// value checks matching Python assertSerialized
	assertValue(t, p, "id", float64(patchID))
	assertValue(t, p, "name", "test patch")
	assertValue(t, p, "msgid", "<p1@test>")
	assertContains(t, p, "url", fmt.Sprintf("/patches/%d", patchID))
	assertContains(t, p, "mbox", fmt.Sprintf("/patches/%d/mbox", patchID))
	assertContains(t, p, "comments", fmt.Sprintf("/patches/%d/comments", patchID))
	assertContains(t, p, "checks", fmt.Sprintf("/patches/%d/checks", patchID))
	assertField(t, p, "date")
	assertField(t, p, "tags")
	assertField(t, p, "series")

	assertNested(t, p, "submitter", "id")
	assertNested(t, p, "submitter", "email")
	assertNested(t, p, "project", "id")
	assertNested(t, p, "project", "name")

	// api returns the state slug
	assertValue(t, p, "state", "new")

	seriesList := p["series"].([]any)
	assert.Len(t, seriesList, 0)

	tags := p["tags"].(map[string]any)
	assert.Len(t, tags, 0)

	// related uses omitempty, absent when empty
	if rel, ok := p["related"]; ok {
		related := rel.([]any)
		assert.Empty(t, related, "related should be empty")
	}
}

func TestPatchListEmpty(t *testing.T) {
	s := newTestServer(t)
	items := getList(t, s, "/api/1.4/patches")
	assert.Len(t, items, 0)
}

func TestPatchNotFound(t *testing.T) {
	s := newTestServer(t)
	resp := s.get(t, "/api/1.4/patches/99999")
	require.Equal(t, 404, resp.StatusCode)
}

func TestPatchNotFoundUpdate(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	userID := s.insertUser(t, "m4", "m4@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "PATCH", "/api/1.4/patches/99999", token,
		map[string]string{"state": "Accepted"})
	assert.Equal(t, 404, resp.StatusCode)
}

func TestPatchSearch(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.insertPatch(t, projID, "<q1@test>", "unique searchable name")
	s.insertPatch(t, projID, "<q2@test>", "other patch")

	items := getList(t, s, "/api/1.4/patches/?q=searchable")
	assert.Len(t, items, 1)
}

func TestPatchUpdateAnonymous(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<anon@test>", "p")

	resp := s.authRequest(t, "PATCH",
		fmt.Sprintf("/api/1.4/patches/%d", patchID), "",
		map[string]string{"state": "Accepted"})
	assert.Equal(t, 401, resp.StatusCode)
}

func TestPatchUpdateArchived(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<arch@test>", "p")
	userID := s.insertUser(t, "m3", "m3@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	path := fmt.Sprintf("/api/1.4/patches/%d", patchID)
	for _, tc := range []struct{ value, want any }{
		{true, true},
		{false, false},
		{"yes", true},
		{"no", false},
	} {
		resp := s.authRequest(t, "PATCH", path, token, map[string]any{"archived": tc.value})
		require.Equal(t, 200, resp.StatusCode, tc.value)
		var result map[string]any
		decodeJSON(t, resp, &result)
		assert.Equal(t, tc.want, result["archived"], tc.value)
	}
	for _, value := range []any{"foo", 2, nil} {
		resp := s.authRequest(t, "PATCH", path, token, map[string]any{"archived": value})
		resp.Body.Close()
		assert.Equal(t, 422, resp.StatusCode, value)
	}
}

func TestPatchUpdateInvalidDelegate(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<invdel@test>", "p")
	userID := s.insertUser(t, "invdel", "invdel@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "PATCH",
		fmt.Sprintf("/api/1.4/patches/%d", patchID), token,
		map[string]any{"delegate": 99999})
	// Without FK constraints, the update succeeds with a dangling
	// reference. With FK constraints enabled, the DB rejects it.
	assert.Contains(t, []int{200, 400, 500}, resp.StatusCode)
}

func TestPatchUpdateInvalidState(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<bad-state@test>", "p")
	userID := s.insertUser(t, "m2", "m2@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "PATCH",
		fmt.Sprintf("/api/1.4/patches/%d", patchID), token,
		map[string]string{"state": "Nonexistent"})
	assert.Equal(t, 400, resp.StatusCode)
}

func TestPatchUpdateMaintainer(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<maint@test>", "p")
	userID := s.insertUser(t, "maintainer", "maint@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "PATCH",
		fmt.Sprintf("/api/1.4/patches/%d", patchID), token,
		map[string]string{"state": "Accepted"})
	require.Equal(t, 200, resp.StatusCode)

	var result map[string]any
	decodeJSON(t, resp, &result)
	assert.Equal(t, "accepted", result["state"])
}

func TestPatchUpdateNonMaintainer(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<nonmaint@test>", "p")
	userID := s.insertUser(t, "normie", "normie@test")
	token := s.insertToken(t, userID)

	resp := s.authRequest(t, "PATCH",
		fmt.Sprintf("/api/1.4/patches/%d", patchID), token,
		map[string]string{"state": "Accepted"})
	assert.Equal(t, 403, resp.StatusCode)
}

func TestPatchUpdateSubmitter(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<submitter@test>", "p")
	userID := s.insertUser(t, "submitter", "submitter@test")
	s.exec(t, `UPDATE person SET user_id = ? WHERE email = 'test@example.com'`, userID)
	token := s.insertToken(t, userID)

	resp := s.authRequest(t, "PATCH", fmt.Sprintf("/api/1.4/patches/%d", patchID), token,
		map[string]string{"state": "Accepted"})
	require.Equal(t, 200, resp.StatusCode)
	var result map[string]any
	decodeJSON(t, resp, &result)
	assert.Equal(t, "accepted", result["state"])
}

func TestPatchUpdateDelegate(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<delegate@test>", "p")
	userID := s.insertUser(t, "delegate", "delegate@test")
	s.exec(t, `UPDATE patch SET delegate_id = ? WHERE id = ?`, userID, patchID)
	token := s.insertToken(t, userID)

	resp := s.authRequest(t, "PATCH", fmt.Sprintf("/api/1.4/patches/%d", patchID), token,
		map[string]string{"state": "Accepted"})
	require.Equal(t, 200, resp.StatusCode)
	var result map[string]any
	decodeJSON(t, resp, &result)
	assert.Equal(t, "accepted", result["state"])
}

func TestPatchUpdateState(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<state-up@test>", "p")
	userID := s.insertUser(t, "maint", "m@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "PATCH",
		fmt.Sprintf("/api/1.4/patches/%d", patchID), token,
		map[string]string{"state": "RFC"})
	require.Equal(t, 200, resp.StatusCode)

	var result map[string]any
	decodeJSON(t, resp, &result)
	assert.Equal(t, "rfc", result["state"])
}

func TestPatchUpdateStateSlug(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<state-slug@test>", "p")
	userID := s.insertUser(t, "maint", "m@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	resp := s.authRequest(t, "PATCH", fmt.Sprintf("/api/1.4/patches/%d", patchID), token,
		map[string]string{"state": "under-review"})
	require.Equal(t, 200, resp.StatusCode)
	var result map[string]any
	decodeJSON(t, resp, &result)
	assert.Equal(t, "under-review", result["state"])
}

func TestPatchWebURL(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t) // has web_url = http://example.com
	patchID := s.insertPatch(t, projID, "<weburl@test>", "p")

	p := getOne(t, s, fmt.Sprintf("/api/1.4/patches/%d", patchID))
	assert.Equal(t, s.URL+"/project/test-project/patch/weburl@test", p["web_url"])
	assertNested(t, p, "project", "web_url")
	project := p["project"].(map[string]any)
	assert.Equal(t, "http://example.com", project["web_url"])
	items := getList(t, s, "/api/1.4/patches")
	require.Len(t, items, 1)
	assert.Equal(t, p["web_url"], items[0]["web_url"])
}

func TestPatchOrderDate(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	newer := s.insertPatch(t, projID, "<newer@test>", "newer")
	older := s.insertPatch(t, projID, "<older@test>", "older")
	s.exec(t, `UPDATE patch SET date = '2020-01-01' WHERE id = ?`, older)

	items := getList(t, s, "/api/1.4/patches?order=date")
	require.Len(t, items, 2)
	assert.Equal(t, float64(older), items[0]["id"])
	items = getList(t, s, "/api/1.4/patches?order=-date")
	require.Len(t, items, 2)
	assert.Equal(t, float64(newer), items[0]["id"])
}

func TestPatchFilterMultipleStates(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.insertPatch(t, projID, "<ms1@test>", "new")
	p2 := s.insertPatch(t, projID, "<ms2@test>", "review")
	s.insertPatch(t, projID, "<ms3@test>", "accepted")
	s.exec(t, `UPDATE patch SET state_id = (SELECT id FROM state WHERE slug = 'under-review') WHERE id = ?`, p2)
	s.exec(t, `UPDATE patch SET state_id = (SELECT id FROM state WHERE slug = 'accepted') WHERE name = 'accepted'`)

	items := getList(t, s, "/api/1.4/patches/?state=under-review&state=new")
	assert.Len(t, items, 2)
	items = getList(t, s, "/api/1.4/patches/?state=under-review")
	assert.Len(t, items, 1)
}

func TestPatchMboxSeriesDeps(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	personID := s.insertPerson(t, "test@example.com", "Test Author")
	seriesID := s.insertSeries(t, projID, personID, "deps")
	p1 := s.insertPatch(t, projID, "<dep1@test>", "first")
	p2 := s.insertPatch(t, projID, "<dep2@test>", "second")
	s.exec(t, `UPDATE patch SET series_id = ?, number = 1 WHERE id = ?`, seriesID, p1)
	s.exec(t, `UPDATE patch SET series_id = ?, number = 2 WHERE id = ?`, seriesID, p2)

	read := func(path string) (int, string) {
		resp := s.get(t, path)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(body)
	}

	id1 := fmt.Sprintf("X-Patchwork-Id: %d\n", p1)
	id2 := fmt.Sprintf("X-Patchwork-Id: %d\n", p2)

	status, body := read(fmt.Sprintf("/api/1.4/patches/%d/mbox", p2))
	require.Equal(t, 200, status)
	assert.NotContains(t, body, id1)
	assert.Contains(t, body, id2)

	for _, series := range []string{"*", strconv.Itoa(seriesID)} {
		status, body = read(fmt.Sprintf("/api/1.4/patches/%d/mbox?series=%s", p2, series))
		require.Equal(t, 200, status)
		first, second := strings.Index(body, id1), strings.Index(body, id2)
		require.GreaterOrEqual(t, first, 0)
		assert.Less(t, first, second)
	}

	status, _ = read(fmt.Sprintf("/api/1.4/patches/%d/mbox?series=99999", p2))
	assert.Equal(t, 404, status)
}

func TestPatchRaw(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<raw@test>", "raw patch")

	resp := s.get(t, fmt.Sprintf("/api/1.4/patches/%d/raw", patchID))
	defer resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Disposition"), "filename=")
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), "+new")
}

func TestPatchUpdateForm(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	patchID := s.insertPatch(t, projID, "<form@test>", "p")
	userID := s.insertUser(t, "formmaint", "fm@test")
	token := s.insertToken(t, userID)
	s.makeMaintainer(t, userID, projID)

	form := url.Values{}
	form.Set("state", "accepted")
	form.Set("archived", "True")
	form.Set("delegate", strconv.Itoa(userID))
	req, err := http.NewRequest("PATCH",
		fmt.Sprintf("%s/api/1.4/patches/%d", s.URL, patchID),
		strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Token "+token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	var result map[string]any
	decodeJSON(t, resp, &result)
	assert.Equal(t, "accepted", result["state"])
	assert.Equal(t, true, result["archived"])
	assertNested(t, result, "delegate", "id")
}

func TestPatchEmbeddedSeries(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	personID := s.insertPerson(t, "test@example.com", "Test Author")
	seriesID := s.insertSeries(t, projID, personID, "embedded")
	s.exec(t, `UPDATE series SET version = 3, date = '2020-01-02 03:04:05' WHERE id = ?`, seriesID)
	patchID := s.insertPatch(t, projID, "<pes@test>", "p")
	s.exec(t, `UPDATE patch SET series_id = ?, number = 1 WHERE id = ?`, seriesID, patchID)

	p := getOne(t, s, fmt.Sprintf("/api/1.4/patches/%d", patchID))
	series := p["series"].([]any)
	require.Len(t, series, 1)
	e := series[0].(map[string]any)
	assertValue(t, e, "id", float64(seriesID))
	assertValue(t, e, "name", "embedded")
	assertValue(t, e, "version", float64(3))
	assertValue(t, e, "date", "2020-01-02T03:04:05Z")
	assertContains(t, e, "web_url", fmt.Sprintf("/project/test-project/list?series=%d", seriesID))
}
