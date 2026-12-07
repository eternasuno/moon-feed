package scenario

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/fingerprint"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func TestReadingFeedDataWithCtxFeeds_LiveFetchOnFirstCall(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: emptyRSS})
	s1 := f.createFeed(t, "S1", rssURL, nil)
	f.clock.Advance(time.Minute)
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	s2 := f.createFeed(t, "S2", atomURL, nil)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	code := fmt.Sprintf(`
local feeds = ctx.feeds()
assert(#feeds == 2, "expected both feeds")
local a, b = feeds[1], feeds[2]
assert(a.id == %q and a.url == %q, "RSS identity/order")
assert(b.id == %q and b.url == %q, "Atom identity/order")
assert(a.title == "RSS channel" and a.link == "https://upstream.test/" and a.description == "RSS description", "RSS metadata")
assert(b.title == "Atom channel" and b.link == "https://upstream.test/atom-home" and b.description == "Atom description", "Atom metadata")
assert(#a.items == 1 and #b.items == 1, "live items")
local item = a.items[1]
assert(item.title == "RSS item" and item.link == "https://upstream.test/article", "item identity")
assert(item.description == "RSS summary" and item.content == "RSS body", "item text")
assert(item.pub_date == %d, "item publication time")
assert(item.id == %q, "item fingerprint")
`, s1.ID, rssURL, s2.ID, atomURL, time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC).UnixMilli(),
		fingerprint.Hash(&s1.ID, new("RSS item"), new("RSS summary"), new("RSS body"), new("https://upstream.test/article")))
	id := f.createScript(t, "P", code+emptyChannel, s2.ID, s1.ID)
	f.runDue(t)
	if run := f.script(t, id).LastRun; run == nil || run.Status != "succeeded" {
		t.Fatalf("live feed run did not succeed: %+v", run)
	}

	f.published(t, id, "Empty")
	for _, address := range []string{rssURL, atomURL} {
		if count := f.transport.count(address); count != 2 {
			t.Fatalf("%s fetched %d times, want validation plus one live fetch", address, count)
		}
	}
}

func TestReadingFeedDataWithCtxFeeds_RepeatedCalls(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	code := `
local a, b = ctx.feeds(), ctx.feeds()
assert(#a == 1 and #b == 1 and #a[1].items == 1 and #b[1].items == 1)
local function same(a, b)
  for key, v in pairs(a) do
    if type(v) == "table" then same(v, b[key]) else assert(v == b[key], key) end
  end
  for key in pairs(b) do assert(a[key] ~= nil, key) end
end
same(a, b)
` + emptyChannel
	id := f.createScript(t, "P", code, feed.ID)
	f.runDue(t)
	f.published(t, id, "Empty")
	if count := f.transport.count(rssURL); count != 2 {
		t.Fatalf("validation plus repeated reads fetched %d times, want 2", count)
	}
}

func TestReadingFeedDataWithCtxFeeds_NoCallNoFetch(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	f.transport.set(rssURL, upstreamResponse{err: errors.New("unexpected live fetch")})
	id := f.createScript(t, "P", emptyChannel, feed.ID)
	f.runDue(t)
	f.published(t, id, "Empty")
	if count := f.transport.count(rssURL); count != 1 {
		t.Fatalf("fetched %d times, want validation only", count)
	}
}

func TestReadingFeedDataWithCtxFeeds_FirstNThenDeduplicate(t *testing.T) {
	f := newFixture(t)
	const duplicate = `<item><title>A</title><pubDate>Thu, 01 Jan 2026 09:00:00 +0000</pubDate></item>`
	const first = `<item><title>A</title><pubDate>Thu, 01 Jan 2026 08:00:00 +0000</pubDate></item>`
	f.transport.set(rssURL, upstreamResponse{body: rssHeader + first + duplicate + `<item><title>B</title></item>` + rssFooter})
	feed := f.createFeed(t, "S", rssURL, new(2))
	code := fmt.Sprintf(`
local items = ctx.feeds()[1].items
assert(#items == 1 and items[1].title == "A", "expected only A after limiting and deduplicating")
assert(items[1].pub_date == %d, "expected first duplicate to win")
`, time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC).UnixMilli())
	id := f.createScript(t, "P", code+emptyChannel, feed.ID)
	f.runDue(t)
	f.published(t, id, "Empty")
}

func TestReadingFeedDataWithCtxFeeds_FieldMapping(t *testing.T) {
	for _, tc := range []struct{ name, field, rss, atom string }{
		{"description", "description", "RSS summary", "Atom summary"},
		{"content", "content", "RSS body", "Atom body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.transport.set(rssURL, upstreamResponse{body: oneRSS})
			f.transport.set(atomURL, upstreamResponse{body: oneAtom})
			s1 := f.createFeed(t, "S1", rssURL, nil)
			s2 := f.createFeed(t, "S2", atomURL, nil)
			code := fmt.Sprintf(`local feeds=ctx.feeds(); assert(feeds[1].items[1].%s == %q); assert(feeds[2].items[1].%s == %q); `, tc.field, tc.rss, tc.field, tc.atom)
			id := f.createScript(t, "P", code+emptyChannel, s1.ID, s2.ID)
			f.runDue(t)
			f.published(t, id, "Empty")
		})
	}
}

func TestReadingFeedDataWithCtxFeeds_MissingValues(t *testing.T) {
	f := newFixture(t)
	const entries = `<item><title>No date</title><description></description></item><item><title>Bad date</title><pubDate>not a date</pubDate></item>`
	f.transport.set(rssURL, upstreamResponse{body: rssHeader + entries + rssFooter})
	feed := f.createFeed(t, "S", rssURL, nil)
	const code = `
local items = ctx.feeds()[1].items
assert(#items == 2 and items[1].title == "No date" and items[2].title == "Bad date")
for _, item in ipairs(items) do
  assert(item.pub_date == nil and item.link == nil and item.description == nil and item.content == nil)
end
` + emptyChannel
	id := f.createScript(t, "P", code, feed.ID)
	f.runDue(t)
	f.published(t, id, "Empty")
}

func TestReadingFeedDataWithCtxFeeds_AScriptWithoutFeeds(t *testing.T) {
	f := newFixture(t)
	const code = `local feeds=ctx.feeds(); assert(type(feeds) == "table" and next(feeds) == nil and #feeds == 0); ` + emptyChannel
	id := f.createScript(t, "P", code)
	f.runDue(t)
	f.published(t, id, "Empty")
}

func TestReadingFeedDataWithCtxFeeds_AnyFetchFailureFailsTheRun(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response upstreamResponse
		reason   string
	}{
		{"network", upstreamResponse{err: errors.New("fixture connection reset")}, "fixture connection reset"},
		{"timeout", upstreamResponse{err: context.DeadlineExceeded}, "context deadline exceeded"},
		{"non-2xx", upstreamResponse{status: http.StatusBadGateway}, "HTTP 502"},
		{"invalid feed", upstreamResponse{body: "this is not a feed"}, "parse feed"},
		{"over size limit", upstreamResponse{body: strings.Repeat("x", settings.MaxBodyBytes+1)}, fmt.Sprintf("response exceeds %d bytes", settings.MaxBodyBytes)},
		{"egress redirect", upstreamResponse{status: http.StatusFound, header: http.Header{"Location": {"ftp://upstream.test/feed"}}}, `redirect scheme "ftp" is not allowed`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.transport.set(rssURL, upstreamResponse{body: oneRSS})
			f.transport.set(atomURL, upstreamResponse{body: oneAtom})
			s1 := f.createFeed(t, "S1", rssURL, nil)
			s2 := f.createFeed(t, "S2", atomURL, nil)
			const seed = `ctx.cache("keep", function() return "cached" end); local f=ctx.feeds(); assert(#f == 2); ` + emptyChannel
			id := f.createScript(t, "P", seed, s1.ID, s2.ID)
			f.runDue(t)
			before := f.output(t, id, http.StatusOK).Body.String()
			f.transport.set(atomURL, tc.response)
			f.nextVersion(t, id, `ctx.feeds(); `+emptyChannel)
			f.assertFailure(t, id, `feed "S2"`, tc.reason)
			if got := f.output(t, id, http.StatusOK).Body.String(); got != before {
				t.Fatal("failed fetch replaced the published output")
			}

			f.assertCache(t, id, "keep", `"cached"`)
		})
	}
}

func TestReadingFeedDataWithCtxFeeds_AValidEmptyFeedIsNotAFailure(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: emptyRSS})
	feed := f.createFeed(t, "S1", rssURL, nil)
	code := fmt.Sprintf(`local f=ctx.feeds(); assert(#f == 1 and f[1].id == %q and type(f[1].items) == "table" and next(f[1].items) == nil); `, feed.ID)
	id := f.createScript(t, "P", code+emptyChannel, feed.ID)
	f.runDue(t)
	f.published(t, id, "Empty")
}
