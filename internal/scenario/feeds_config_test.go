package scenario

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestManagingFeeds_AddAFeed(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "", rssURL, nil)
	if feed.ID == "" || feed.URL != rssURL || feed.Name != "RSS channel" || feed.MaxItems != nil {
		t.Fatalf("saved feed = %+v, want N to follow the global default", feed)
	}

	if calls := f.transport.count(rssURL); calls != 1 {
		t.Fatalf("validation fetched URL %d times, want once", calls)
	}

	updated := f.request(t, http.MethodPatch, feedsPath+"/"+feed.ID, catalog.FeedPatch{MaxItems: catalog.Some(3)}, http.StatusOK)
	if got := decode[catalog.Feed](t, updated).MaxItems; got == nil || *got != 3 {
		t.Fatalf("updated N = %v, want 3", got)
	}

	f.transport.set(atomURL, upstreamResponse{status: http.StatusServiceUnavailable})
	bad := f.request(t, http.MethodPost, feedsPath, catalog.FeedInput{URL: atomURL}, http.StatusUnprocessableEntity)
	assertContains(t, bad.Body.String(), `"field":"url"`, "HTTP 503")
	if calls := f.transport.count(atomURL); calls != 1 {
		t.Fatalf("failed validation fetched URL %d times, want once", calls)
	}

	list := decode[[]catalog.Feed](t, f.request(t, http.MethodGet, feedsPath, nil, http.StatusOK))
	if len(list) != 1 || list[0].ID != feed.ID || list[0].MaxItems == nil || *list[0].MaxItems != 3 {
		t.Fatalf("persisted feeds after rejected save = %+v", list)
	}

	reset := f.request(t, http.MethodPatch, feedsPath+"/"+feed.ID, catalog.FeedPatch{MaxItems: catalog.Null[int]()}, http.StatusOK)
	if got := decode[catalog.Feed](t, reset).MaxItems; got != nil {
		t.Fatalf("reset N = %d, want the global default", *got)
	}
}

func TestManagingFeeds_DefaultNFollowsTheGlobalSetting(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: rssHeader +
		`<item><title>A</title></item><item><title>B</title></item><item><title>C</title></item>` + rssFooter})
	feed := f.createFeed(t, "S", rssURL, nil)
	prefs := f.prefs.Get()
	prefs.DefaultMaxItems = 2
	f.request(t, http.MethodPut, "/api/settings", prefs, http.StatusOK)
	id := f.createScript(t, "P", `assert(#ctx.feeds()[1].items == 2, "expected the global N")`+"\n"+emptyChannel, feed.ID)
	f.runDue(t)
	f.published(t, id, "Empty")
}

func TestManagingFeeds_DeleteAFeedSelectedByScripts(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	const code = `local f = ctx.feeds()[1]; return {title=f and f.title or "No selection", link="", description="", items={}}`
	p := f.createScript(t, "P", code, feed.ID)
	q := f.createScript(t, "Q", code, feed.ID)
	f.runDue(t)

	// The frontend suite checks the confirmation copy. This API supplies its script list.
	info := decode[catalog.Feed](t, f.request(t, http.MethodGet, feedsPath+"/"+feed.ID, nil, http.StatusOK))
	want := []catalog.ScriptRef{{ID: p, Name: "P"}, {ID: q, Name: "Q"}}
	if !slices.Equal(info.UsedBy, want) {
		t.Fatalf("used_by = %+v, want %+v", info.UsedBy, want)
	}

	before := map[string]string{}
	for _, id := range []string{p, q} {
		f.published(t, id, "RSS channel")
		before[id] = f.output(t, id, http.StatusOK).Body.String()
	}

	f.request(t, http.MethodDelete, feedsPath+"/"+feed.ID, nil, http.StatusNoContent)
	f.request(t, http.MethodGet, feedsPath+"/"+feed.ID, nil, http.StatusNotFound)
	for _, id := range []string{p, q} {
		if got := f.script(t, id).FeedIDs; len(got) != 0 {
			t.Fatalf("script %s still selects %v", id, got)
		}

		if got := f.output(t, id, http.StatusOK).Body.String(); got != before[id] {
			t.Fatalf("deleting a feed changed script %s output", id)
		}
	}

	f.clock.Advance(time.Hour)
	f.runDue(t)
	f.published(t, p, "No selection")
	f.published(t, q, "No selection")
}
