// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmptyListsReturnArray(t *testing.T) {
	s := newTestServer(t)
	for _, ep := range []string{
		"/api/1.4/patches", "/api/1.4/covers", "/api/1.4/series",
		"/api/1.4/projects", "/api/1.4/people", "/api/1.4/events",
		"/api/1.4/bundles",
	} {
		t.Run(ep, func(t *testing.T) {
			resp := s.get(t, ep)
			assert.Equal(t, 200, resp.StatusCode)
			var items []map[string]any
			decodeJSON(t, resp, &items)
			assert.NotNil(t, items, "expected [], got null")
		})
	}
}

func TestIndexEndpoint(t *testing.T) {
	s := newTestServer(t)
	index := getOne(t, s, "/api/1.4")
	for _, key := range []string{"patches", "covers", "series", "projects", "people", "events", "bundles"} {
		assertField(t, index, key)
	}
}

func TestIndexVersionPrefix(t *testing.T) {
	s := newTestServer(t)
	resp := s.get(t, "/api/1.4")
	require.Equal(t, 200, resp.StatusCode)
}

func TestPagination(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	for i := 0; i < 5; i++ {
		s.insertPatch(t, projID,
			fmt.Sprintf("<page-%d@test>", i),
			fmt.Sprintf("patch %d", i))
	}

	resp := s.get(t, "/api/1.4/patches/?per_page=2&page=1")
	require.Equal(t, 200, resp.StatusCode)

	link := resp.Header.Get("Link")
	assert.NotEmpty(t, link, "missing Link header")
	// pwclient requires the next page to come first
	assert.True(t, strings.HasPrefix(link, "</api/1.4/patches/?page=2&per_page=2>; rel=\"next\", "), link)

	var patches []map[string]any
	decodeJSON(t, resp, &patches)
	assert.Len(t, patches, 2)

	// page 2
	resp = s.get(t, "/api/1.4/patches/?per_page=2&page=2")
	decodeJSON(t, resp, &patches)
	assert.Len(t, patches, 2)

	// page 3 (last)
	resp = s.get(t, "/api/1.4/patches/?per_page=2&page=3")
	decodeJSON(t, resp, &patches)
	assert.Len(t, patches, 1)
}

func TestPaginationKeepsFilters(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	for i := range 3 {
		s.insertPatch(t, projID, fmt.Sprintf("<filtered-%d@test>", i), "patch")
	}
	resp := s.get(t, "/api/1.4/patches?project=test-project&per_page=1&order=date")
	defer resp.Body.Close()
	link := resp.Header.Get("Link")
	assert.Contains(t, link, "</api/1.4/patches?order=date&page=2&per_page=1&project=test-project>; rel=\"next\"")
	assert.Equal(t, 3, strings.Count(link, "project=test-project"))
}

func TestReadWithoutAuth(t *testing.T) {
	s := newTestServer(t)
	projID := s.insertProject(t)
	s.insertPatch(t, projID, "<noauth@test>", "public patch")

	for _, path := range []string{
		"/api/1.4/projects",
		"/api/1.4/patches",
		"/api/1.4/covers",
		"/api/1.4/series",
		"/api/1.4/events",
	} {
		resp := s.get(t, path)
		assert.Equal(t, 200, resp.StatusCode, path)
		resp.Body.Close()
	}
}

func TestOrderExpr(t *testing.T) {
	order := func(o string) string {
		return SearchParams{Order: o}.orderExpr("t", "t.id DESC", "id", "name")
	}
	assert.Equal(t, "t.id DESC", order(""))
	assert.Equal(t, "t.id DESC", order("date"))
	assert.Equal(t, "t.id DESC", order("name; DROP TABLE t"))
	assert.Equal(t, "t.id ASC", order("id"))
	assert.Equal(t, "t.id DESC", order("-id"))
	assert.Equal(t, "t.name ASC, t.id ASC", order("name"))
	assert.Equal(t, "t.name DESC, t.id DESC", order("-name"))
}

func TestUnversionedRedirectKeepsQuery(t *testing.T) {
	s := newTestServer(t)
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for _, method := range []string{"GET", "PATCH"} {
		req, err := http.NewRequest(method, s.URL+"/api/patches/?project=foo&state=new&state=rfc", nil)
		require.NoError(t, err)
		resp, err := client.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusPermanentRedirect, resp.StatusCode)
		assert.Equal(t, "/api/1.4/patches/?project=foo&state=new&state=rfc",
			resp.Header.Get("Location"))
	}
}
