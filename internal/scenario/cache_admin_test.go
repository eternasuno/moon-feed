package scenario

import (
	"net/http"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/catalog"
)

func (f *fixture) assertCacheKeys(t *testing.T, id string, keys ...string) []cache.Entry {
	t.Helper()
	rec := f.request(t, http.MethodGet, scriptsPath+"/"+id+"/cache", nil, http.StatusOK)
	page := decode[cache.Page](t, rec)
	if page.TotalCount != int64(len(keys)) || len(page.Entries) != len(keys) {
		t.Fatalf("cache page = %+v, want keys %v", page, keys)
	}

	for i, key := range keys {
		if page.Entries[i].Key != key {
			t.Fatalf("cache entry %d = %q, want %q", i, page.Entries[i].Key, key)
		}
	}

	return page.Entries
}

func (f *fixture) deleteCacheEntries(t *testing.T, id string, want int, entryIDs ...string) {
	t.Helper()
	body := map[string][]string{"entry_ids": entryIDs}
	rec := f.request(t, http.MethodPost, scriptsPath+"/"+id+"/cache/delete", body, http.StatusOK)
	result := decode[struct{ Deleted int }](t, rec)
	if result.Deleted != want {
		t.Fatalf("deleted %d entries, want %d", result.Deleted, want)
	}
}

func TestCache_TheUserDeletesSelectedCacheEntries(t *testing.T) {
	f := newFixture(t)
	p := f.createScript(t, "P", `
ctx.cache("k1", function() return "first" end)
ctx.cache("k2", function() return "second" end)
ctx.cache("k3", function() return "third" end)
`+emptyChannel)
	q := f.createScript(t, "Q", `ctx.cache("k1", function() return "other" end); `+emptyChannel)
	f.runDue(t)
	entries := f.assertCacheKeys(t, p, "k1", "k2", "k3")
	other := f.assertCacheKeys(t, q, "k1")
	f.deleteCacheEntries(t, p, 2, entries[0].ID, entries[1].ID, other[0].ID)
	f.assertCacheKeys(t, p, "k3")
	f.assertCache(t, q, "k1", `"other"`)

	f.nextVersion(t, p, `
ctx.cache("k1", function() ctx.log("computed k1"); return "new" end)
assert(ctx.cache("k3", function() error("lost k3") end) == "third")
`+emptyChannel)
	state := f.script(t, p)
	if state.LastRun == nil || state.LastRun.Status != "succeeded" {
		t.Fatalf("later run failed: %+v", state.LastRun)
	}

	if logs := state.LastLogs; len(logs) != 1 || logs[0] != "computed k1" {
		t.Fatalf("expected k1 to be computed once, got logs %v", logs)
	}

	f.assertCache(t, p, "k1", `"new"`)
}

func TestCache_DeletingEntriesWhileARunIsInProgress(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "Source", rssURL, nil)
	id := f.createScript(t, "P", `ctx.cache("k1", function() return "saved" end); `+emptyChannel, feed.ID)
	f.runDue(t)
	f.published(t, id, "Empty")
	entries := f.assertCacheKeys(t, id, "k1")

	const code = `
local title = ctx.cache("k1", function() error("expected k1 hit") end)
ctx.feeds()
ctx.cache("k2", function() return "second" end)
ctx.cache("k1", function() return "again" end)
return {title=title, link="", description="", items={}}`
	f.patchScript(t, id, catalog.ScriptPatch{Code: new(code)})
	f.clock.Advance(time.Hour)
	blocked := f.transport.block(rssURL, oneRSS)
	f.startSchedulerWithBlockedFetch(t, blocked)
	f.deleteCacheEntries(t, id, 1, entries[0].ID)
	close(blocked.release)
	f.drainRuns(t)

	f.published(t, id, "saved")
	f.assertCache(t, id, "k1", `"again"`)
	f.assertCache(t, id, "k2", `"second"`)
}
