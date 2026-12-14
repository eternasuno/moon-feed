package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
)

const cachePath = "/api/scripts/script/cache"

type fakeCache struct {
	scriptID string
	query    cache.ListQuery
	ids      []string
	err      error
}

func (c *fakeCache) List(_ context.Context, scriptID string, query cache.ListQuery) (cache.Page, error) {
	c.scriptID, c.query = scriptID, query

	return cache.Page{TotalCount: 2, TotalBytes: 9, Entries: []cache.Entry{}}, c.err
}

func (c *fakeCache) Get(_ context.Context, scriptID, entryID string) (cache.EntryValue, error) {
	c.scriptID = scriptID

	return cache.EntryValue{Entry: cache.Entry{ID: entryID, Key: "key", SizeBytes: 3}, Value: "abc"}, c.err
}

func (c *fakeCache) DeleteEntries(_ context.Context, scriptID string, ids []string) (int64, error) {
	c.scriptID, c.ids = scriptID, ids

	return 1, c.err
}

func newCacheFixture(t *testing.T, entries *fakeCache) routeFixture {
	t.Helper()
	api := New(Deps{
		Cache: entries,
		Clock: clock.NewFake(time.Unix(1000, 0)),
		Config: config.Config{
			AppURL:        &url.URL{Scheme: "https", Host: authHost},
			Password:      authPassword,
			SessionSecret: []byte("test-secret"),
		},
	})

	return routeFixture{api: api, cookie: loginCookie(t, api, "https", authJSON)}
}

func TestListCache(t *testing.T) {
	entries := &fakeCache{}
	f := newCacheFixture(t, entries)
	for _, tc := range []struct {
		params string
		want   cache.ListQuery
	}{
		{"", cache.ListQuery{Limit: 100}},
		{"?limit=", cache.ListQuery{Limit: 100}},
		{"?prefix=a%2Fb&after=c%2Bd&limit=7", cache.ListQuery{Prefix: "a/b", After: "c+d", Limit: 7}},
	} {
		rec := f.request(t, http.MethodGet, cachePath+tc.params, "", http.StatusOK)
		assertJSON(t, rec, `{"total_count":2,"total_bytes":9,"entries":[],"next_after":null}`)
		if entries.scriptID != "script" || entries.query != tc.want {
			t.Fatalf("%q: got script %q, query %+v", tc.params, entries.scriptID, entries.query)
		}
	}

	rec := f.request(t, http.MethodGet, cachePath+"?limit=abc", "", http.StatusUnprocessableEntity)
	assertJSON(t, rec, `{"error":{"code":"validation","field":"limit","message":"must be an integer"}}`)
}

func TestGetCacheEntry(t *testing.T) {
	entries := &fakeCache{}
	f := newCacheFixture(t, entries)
	rec := f.request(t, http.MethodGet, cachePath+"/delete", "", http.StatusOK)
	assertJSON(t, rec, `{"id":"delete","key":"key","size_bytes":3,"created_at":0,"value":"abc","truncated":false}`)
	if entries.scriptID != "script" {
		t.Fatalf("got script %q", entries.scriptID)
	}
}

func TestDeleteCacheEntries(t *testing.T) {
	entries := &fakeCache{}
	f := newCacheFixture(t, entries)
	path := cachePath + "/delete"
	f.request(t, http.MethodPost, path, `{"entry_ids":["a"],"extra":1}`, http.StatusUnprocessableEntity)
	if entries.ids != nil {
		t.Fatal("invalid request reached DeleteEntries")
	}

	rec := f.request(t, http.MethodPost, path, `{"entry_ids":["a","b"]}`, http.StatusOK)
	assertJSON(t, rec, `{"deleted":1}`)
	if entries.scriptID != "script" || !slices.Equal(entries.ids, []string{"a", "b"}) {
		t.Fatalf("got script %q, ids %v", entries.scriptID, entries.ids)
	}
}

func TestCacheSessionAndNotFound(t *testing.T) {
	f := newCacheFixture(t, &fakeCache{err: apperr.ErrNotFound})
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, cachePath, ""},
		{http.MethodGet, cachePath + "/a", ""},
		{http.MethodPost, cachePath + "/delete", `{"entry_ids":["a"]}`},
	} {
		req := authRequest(tc.method, tc.path, tc.body, testOrigin, authJSON, nil)
		assertErrorCode(t, serveAuth(t, f.api, req, http.StatusUnauthorized), "unauthorized")
		assertErrorCode(t, f.request(t, tc.method, tc.path, tc.body, http.StatusNotFound), "not_found")
	}
}

func TestDeleteCacheEntriesCSRF(t *testing.T) {
	f := newCacheFixture(t, &fakeCache{})
	for _, tc := range []struct{ origin, contentType string }{
		{"https://other.example", authJSON},
		{testOrigin, ""},
		{testOrigin, "text/plain"},
	} {
		req := authRequest(http.MethodPost, cachePath+"/delete", `{"entry_ids":["a"]}`, tc.origin, tc.contentType, f.cookie)
		assertErrorCode(t, serveAuth(t, f.api, req, http.StatusForbidden), "forbidden")
	}
}
