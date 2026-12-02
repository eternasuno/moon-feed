package scenario

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestManagingSubscriptions_AddASubscription(t *testing.T) {
	f := newFixture(t)
	prefs := f.prefs.Get()
	prefs.DefaultMaxItems = 7
	f.request(t, http.MethodPut, "/api/settings", prefs, http.StatusOK)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	sub := f.subscribe(t, "", rssURL, nil)
	if sub.ID == "" || sub.URL != rssURL || sub.Name != "RSS channel" || sub.MaxItems != 7 {
		t.Fatalf("saved subscription = %+v", sub)
	}

	if calls := f.transport.count(rssURL); calls != 1 {
		t.Fatalf("validation fetched URL %d times, want once", calls)
	}

	updated := f.request(t, http.MethodPatch, subsPath+"/"+sub.ID, catalog.SubscriptionPatch{MaxItems: new(3)}, http.StatusOK)
	if got := decode[catalog.Subscription](t, updated).MaxItems; got != 3 {
		t.Fatalf("updated N = %d, want 3", got)
	}

	f.transport.set(atomURL, upstreamResponse{status: http.StatusServiceUnavailable})
	bad := f.request(t, http.MethodPost, subsPath, catalog.SubscriptionInput{URL: atomURL}, http.StatusUnprocessableEntity)
	assertContains(t, bad.Body.String(), `"field":"url"`, "HTTP 503")
	if calls := f.transport.count(atomURL); calls != 1 {
		t.Fatalf("failed validation fetched URL %d times, want once", calls)
	}

	list := decode[[]catalog.Subscription](t, f.request(t, http.MethodGet, subsPath, nil, http.StatusOK))
	if len(list) != 1 || list[0].ID != sub.ID || list[0].MaxItems != 3 {
		t.Fatalf("persisted subscriptions after rejected save = %+v", list)
	}
}

func TestManagingSubscriptions_DeleteASubscriptionSelectedByScripts(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	sub := f.subscribe(t, "S", rssURL, nil)
	const code = `local f = ctx.feeds()[1]; return {title=f and f.title or "No selection", link="", description="", items={}}`
	p := f.createScript(t, "P", code, sub.ID)
	q := f.createScript(t, "Q", code, sub.ID)
	f.runDue(t)

	// The frontend suite checks the confirmation copy. This API supplies its script list.
	info := decode[catalog.Subscription](t, f.request(t, http.MethodGet, subsPath+"/"+sub.ID, nil, http.StatusOK))
	want := []catalog.ScriptRef{{ID: p, Name: "P"}, {ID: q, Name: "Q"}}
	if !slices.Equal(info.UsedBy, want) {
		t.Fatalf("used_by = %+v, want %+v", info.UsedBy, want)
	}

	before := map[string]string{}
	for _, id := range []string{p, q} {
		f.published(t, id, "RSS channel")
		before[id] = f.output(t, id, http.StatusOK).Body.String()
	}

	f.request(t, http.MethodDelete, subsPath+"/"+sub.ID, nil, http.StatusNoContent)
	f.request(t, http.MethodGet, subsPath+"/"+sub.ID, nil, http.StatusNotFound)
	for _, id := range []string{p, q} {
		if got := f.script(t, id).SubscriptionIDs; len(got) != 0 {
			t.Fatalf("script %s still selects %v", id, got)
		}

		if got := f.output(t, id, http.StatusOK).Body.String(); got != before[id] {
			t.Fatalf("deleting a subscription changed script %s output", id)
		}
	}

	f.clock.Advance(time.Hour)
	f.runDue(t)
	f.published(t, p, "No selection")
	f.published(t, q, "No selection")
}
