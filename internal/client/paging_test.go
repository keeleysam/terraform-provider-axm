// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
)

func TestListAllPaginates(t *testing.T) {
	type item struct {
		ID string `json:"id"`
	}

	var mu sync.Mutex
	var queries []url.Values
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.Query())
		mu.Unlock()
		if r.URL.Path != "/v1/things" {
			t.Errorf("path = %q, want /v1/things", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = w.Write([]byte(`{"data":[{"id":"1"},{"id":"2"}],"meta":{"paging":{"limit":1000,"nextCursor":"page2"}}}`))
		case "page2":
			_, _ = w.Write([]byte(`{"data":[{"id":"3"}],"meta":{"paging":{"limit":1000}}}`))
		default:
			t.Errorf("unexpected cursor %q", r.URL.Query().Get("cursor"))
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer api.Close()

	c, _ := newPolicyTestClient(t, api.URL, 1000, nil)
	items, err := listAll[item](context.Background(), c, "/v1/things", url.Values{"fields[things]": {"id"}})
	if err != nil {
		t.Fatalf("listAll returned error: %v", err)
	}

	if len(items) != 3 || items[0].ID != "1" || items[1].ID != "2" || items[2].ID != "3" {
		t.Fatalf("items = %+v, want ids 1, 2, 3 in order", items)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(queries) != 2 {
		t.Fatalf("server saw %d requests, want 2", len(queries))
	}
	for i, q := range queries {
		if q.Get("limit") != "1000" {
			t.Errorf("request %d limit = %q, want 1000", i+1, q.Get("limit"))
		}
		if q.Get("fields[things]") != "id" {
			t.Errorf("request %d dropped the caller's query parameters: %v", i+1, q)
		}
	}
}

func TestListAllPropagatesAPIError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":[{"status":"404","code":"NOT_FOUND","title":"Not Found","detail":"gone"}]}`))
	}))
	defer api.Close()

	c, _ := newPolicyTestClient(t, api.URL, 1000, nil)
	_, err := listAll[Data](context.Background(), c, "/v1/things", nil)
	if !IsNotFound(err) {
		t.Fatalf("err = %v, want a not found APIError", err)
	}
}

func TestPathEscaping(t *testing.T) {
	var mu sync.Mutex
	var gotPath, gotQuery string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPath = r.URL.EscapedPath()
		gotQuery = r.URL.RawQuery
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"id":"x","type":"blueprints"}}`))
	}))
	defer api.Close()

	c, _ := newPolicyTestClient(t, api.URL, 1000, nil)
	if _, err := c.GetBlueprint(context.Background(), "a/../b?x=1", nil); err != nil {
		t.Fatalf("GetBlueprint returned error: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if want := "/v1/blueprints/a%2F..%2Fb%3Fx=1"; gotPath != want {
		t.Fatalf("path = %q, want %q", gotPath, want)
	}
	if gotQuery != "" {
		t.Fatalf("query = %q, want none (the ID must not leak into the query string)", gotQuery)
	}
}
