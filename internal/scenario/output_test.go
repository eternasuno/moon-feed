package scenario

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

const (
	channelTemplate = `return {title=%q, link="https://publication.test/", description="Series", items={%s}}`
	itemTemplate    = `{guid=%q, title=%q, link="https://publication.test/item", description="Episode", pubDate=1767254400000}`
)

func TestReturnValueAndOutput_AValidReturnValuePublishesACompleteFeed(t *testing.T) {
	f := newFixture(t)
	oldItem := fmt.Sprintf(itemTemplate, "old", "Old item")
	id := f.createScript(t, "P", fmt.Sprintf(channelTemplate, "Old channel", oldItem))
	f.runDue(t)
	if before := f.published(t, id, "Old channel"); len(before.Items) != 1 || before.Items[0].GUID != "old" {
		t.Fatalf("initial feed = %+v", before)
	}

	newItem := fmt.Sprintf(itemTemplate, "new", "New item")
	f.nextVersion(t, id, fmt.Sprintf(channelTemplate, "New channel", newItem))
	feed := f.published(t, id, "New channel")
	if feed.Link != "https://publication.test/" || feed.Description != "Series" || len(feed.Items) != 1 {
		t.Fatalf("replacement channel = %+v", feed)
	}

	item := feed.Items[0]
	published := time.UnixMilli(1767254400000)
	if item.GUID != "new" || item.Title != "New item" || item.Link != "https://publication.test/item" || item.Description != "Episode" || item.PublishedParsed == nil || !item.PublishedParsed.Equal(published) {
		t.Fatalf("replacement item = %+v", item)
	}
}

func TestReturnValueAndOutput_AnEmptyFeedIsValid(t *testing.T) {
	f := newFixture(t)
	item := fmt.Sprintf(itemTemplate, "old", "Old item")
	id := f.createScript(t, "P", fmt.Sprintf(channelTemplate, "Old channel", item))
	f.runDue(t)
	if feed := f.published(t, id, "Old channel"); len(feed.Items) != 1 {
		t.Fatalf("initial item count = %d", len(feed.Items))
	}

	f.nextVersion(t, id, emptyChannel)
	feed := f.published(t, id, "Empty")
	if len(feed.Items) != 0 || feed.Link != "https://publication.test/" || feed.Description != "Empty channel" {
		t.Fatalf("empty channel = %+v", feed)
	}
}

func TestReturnValueAndOutput_AnInvalidReturnValueFailsTheWholeRun(t *testing.T) {
	valid := fmt.Sprintf(itemTemplate, "same", "Item")
	for _, tc := range []struct{ name, code, reason string }{
		{"missing channel title", `return {link="", description="",items={}}`, "title: missing"},
		{"missing item guid", fmt.Sprintf(channelTemplate, "Invalid", strings.Replace(valid, `guid="same", `, "", 1)), "items[1].guid: missing"},
		{"non-integer pubDate", fmt.Sprintf(channelTemplate, "Invalid", strings.Replace(valid, "1767254400000", "1.5", 1)), "items[1].pubDate: expected integer"},
		{"duplicate guid", fmt.Sprintf(channelTemplate, "Invalid", valid+","+valid), "items[2].guid: duplicate"},
		{"XML-forbidden guid", fmt.Sprintf(channelTemplate, "Invalid", strings.Replace(valid, `guid="same"`, `guid="bad"..string.char(1)`, 1)), "items[1].guid: contains XML-forbidden characters"},
		{"non-dense items", fmt.Sprintf(channelTemplate, "Invalid", "[2]="+valid), "items[1]: sparse array"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.createScript(t, "P", fmt.Sprintf(channelTemplate, "Published", valid))
			f.runDue(t)
			before := f.output(t, id, http.StatusOK).Body.String()
			f.nextVersion(t, id, tc.code)
			f.assertFailure(t, id, tc.reason)
			if got := f.output(t, id, http.StatusOK).Body.String(); got != before {
				t.Fatal("invalid return replaced output")
			}
		})
	}
}

func TestReturnValueAndOutput_Rendering(t *testing.T) {
	f := newFixture(t)
	const code = `
local control=string.char(1)
local function item(guid, date)
  return {guid=guid, title="A < B & C"..control, link="https://publication.test/?a=1&b=2"..control, description="<b>Text</b>", pubDate=date}
end
return {title="Feed & Friends"..control, link="https://publication.test/", description="Channel", items={item("older", 1767254400000), item("newer", 1767258000000)}}
`
	id := f.createScript(t, "P", code)
	f.runDue(t)
	rec := f.output(t, id, http.StatusOK)
	if contentType := rec.Header().Get("Content-Type"); contentType != "application/rss+xml; charset=utf-8" {
		t.Fatalf("RSS content type = %q", contentType)
	}

	wantOutputURL := origin + "/rss/" + id + ".xml"
	if got := f.outputURL(t, id); got != wantOutputURL {
		t.Fatalf("output URL = %q, want %q", got, wantOutputURL)
	}

	xml := rec.Body.String()
	assertContains(t, xml, `<atom:link href="`+wantOutputURL+`" rel="self"`, `<rss version="2.0"`, `<guid isPermaLink="false">older</guid>`, `<guid isPermaLink="false">newer</guid>`,
		`<pubDate>Thu, 01 Jan 2026 08:00:00 +0000</pubDate>`, `A &lt; B &amp; C`, `&lt;b&gt;Text&lt;/b&gt;`)
	feed := parseRSS(t, xml)
	if feed.Title != "Feed & Friends" || len(feed.Items) != 2 || feed.Items[0].GUID != "older" || feed.Items[1].GUID != "newer" {
		t.Fatalf("RSS channel or ordering = %+v", feed)
	}

	for _, item := range feed.Items {
		if item.Title != "A < B & C" || item.Link != "https://publication.test/?a=1&b=2" || item.Description != "<b>Text</b>" {
			t.Fatalf("reader saw incorrect text: %+v", item)
		}
	}
}

func TestReturnValueAndOutput_UnchangedContentIsNotDownloadedAgain(t *testing.T) {
	f := newFixture(t)
	code := fmt.Sprintf(channelTemplate, "First", fmt.Sprintf(itemTemplate, "one", "One"))
	id := f.createScript(t, "P", code)
	f.runDue(t)
	first := f.output(t, id, http.StatusOK)
	assertContains(t, first.Body.String(), "<lastBuildDate>Thu, 01 Jan 2026 10:00:00 +0000</lastBuildDate>")
	validators := map[string]string{
		"If-None-Match":     first.Header().Get("ETag"),
		"If-Modified-Since": first.Header().Get("Last-Modified"),
	}
	if got := validators["If-Modified-Since"]; got != "Thu, 01 Jan 2026 10:00:00 GMT" {
		t.Fatalf("Last-Modified = %q", got)
	}

	assertConditional := func(status int) {
		t.Helper()
		for header, value := range validators {
			req := outputRequest(t, id)
			req.Header.Set(header, value)
			serve(t, f.api, req, status)
		}
	}

	f.nextVersion(t, id, code)
	if runs := f.runHistory(t, id); len(runs) != 2 || runs[0].Status != "succeeded" {
		t.Fatalf("run history = %+v, want two runs ending in success", runs)
	}

	assertConditional(http.StatusNotModified)
	if got := f.output(t, id, http.StatusOK).Body.String(); got != first.Body.String() {
		t.Fatalf("unchanged content published different XML: %s", got)
	}

	f.nextVersion(t, id, strings.Replace(code, "First", "Second", 1))
	f.published(t, id, "Second")
	assertContains(t, f.output(t, id, http.StatusOK).Body.String(), "<lastBuildDate>Thu, 01 Jan 2026 12:00:00 +0000</lastBuildDate>")
	assertConditional(http.StatusOK)
}

func TestReturnValueAndOutput_OutputBeforeAnySuccess(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", `error("always fails")`)
	f.output(t, id, http.StatusNotFound)
	f.runDue(t)
	f.assertFailure(t, id, "always fails")
	f.output(t, id, http.StatusNotFound)
}

func TestReturnValueAndOutput_AFailedRunKeepsThePreviousOutput(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	before := f.output(t, id, http.StatusOK).Body.String()
	if title := parseRSS(t, before).Title; title != "Empty" {
		t.Fatalf("published title = %q, want %q", title, "Empty")
	}

	f.nextVersion(t, id, `error("first failure")`)
	f.assertFailure(t, id, "first failure")
	f.nextVersion(t, id, `error("latest failure")`)
	f.assertFailure(t, id, "latest failure")
	if got := f.output(t, id, http.StatusOK).Body.String(); got != before {
		t.Fatal("failure changed output")
	}
}

func TestReturnValueAndOutput_ConfigurationChangesDuringARun(t *testing.T) {
	f := newFixture(t)
	const alternateURL = "https://upstream.test/alternate"
	const removedURL = "https://upstream.test/removed"
	const addedURL = "https://upstream.test/added"
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.transport.set(removedURL, upstreamResponse{body: emptyRSS})
	f.transport.set(addedURL, upstreamResponse{body: emptyRSS})
	twoItems := rssHeader + rssItem + `<item><title>Another</title></item>` + rssFooter
	f.transport.set(alternateURL, upstreamResponse{body: twoItems})
	feed := f.createFeed(t, "Edited", rssURL, new(1))
	removed := f.createFeed(t, "Removed", removedURL, nil)
	added := f.createFeed(t, "Added", addedURL, nil)
	oldCode := fmt.Sprintf(`local f=ctx.feeds(); assert(#f == 2 and f[1].url == %q and #f[1].items == 1 and f[2].id == %q); `, rssURL, removed.ID)
	id := f.createScript(t, "P", oldCode+emptyChannel, feed.ID, removed.ID)
	blocked := f.transport.block(rssURL, twoItems)
	run := f.startSchedulerWithBlockedFetch(t, blocked)

	f.request(t, http.MethodPatch, feedsPath+"/"+feed.ID, catalog.FeedPatch{URL: new(alternateURL), MaxItems: catalog.Some(2)}, http.StatusOK)
	newCode := fmt.Sprintf(`local f=ctx.feeds(); assert(#f == 2 and f[1].url == %q and #f[1].items == 2 and f[2].id == %q); `, alternateURL, added.ID)
	newCode += strings.Replace(emptyChannel, `"Empty"`, `"Reconfigured"`, 1)
	f.patchScript(t, id, catalog.ScriptPatch{Code: &newCode, IntervalMin: catalog.Some(15), FeedIDs: &[]string{feed.ID, added.ID}})
	close(blocked.release)
	f.drainRuns(t)
	f.published(t, id, "Empty")
	f.assertDueAt(t, id, f.clock.Now().Add(15*time.Minute))

	f.clock.Advance(15 * time.Minute)
	run.wait(t, f.clock.ready)
	f.drainRuns(t)
	if run := f.script(t, id).LastRun; run == nil || run.Status != "succeeded" {
		t.Fatalf("reconfigured script did not succeed: %+v", run)
	}

	f.published(t, id, "Reconfigured")
}

func TestReturnValueAndOutput_ScriptDeletedDuringARun(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	code := `ctx.feeds(); ctx.cache("after-delete", function() return "value" end); ` + emptyChannel
	id := f.createScript(t, "P", code, feed.ID)
	blocked := f.transport.block(rssURL, oneRSS)
	f.startSchedulerWithBlockedFetch(t, blocked)
	f.request(t, http.MethodDelete, scriptsPath+"/"+id, nil, http.StatusNoContent)
	f.output(t, id, http.StatusNotFound)
	close(blocked.release)
	f.drainRuns(t)
	f.output(t, id, http.StatusNotFound)
	f.request(t, http.MethodGet, scriptsPath+"/"+id, nil, http.StatusNotFound)
	f.assertCache(t, id, "after-delete", "")
}

func TestReturnValueAndOutput_DeletingAScript(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", `ctx.cache("k", function() return "value" end); `+emptyChannel)
	f.runDue(t)
	f.published(t, id, "Empty")
	f.assertCache(t, id, "k", `"value"`)
	f.request(t, http.MethodDelete, scriptsPath+"/"+id, nil, http.StatusNoContent)
	f.output(t, id, http.StatusNotFound)
	f.assertCache(t, id, "k", "")
}

func TestSavingScripts_SyntaxCheck(t *testing.T) {
	f := newFixture(t)
	bad := catalog.ScriptInput{Name: "P", Code: "local valid = 1\nlocal = 2"}
	rec := f.request(t, http.MethodPost, scriptsPath, bad, http.StatusUnprocessableEntity)
	assertContains(t, rec.Body.String(), `"field":"code"`, "script:2:")
	if scripts := decode[[]catalog.ScriptSummary](t, f.request(t, http.MethodGet, scriptsPath, nil, http.StatusOK)); len(scripts) != 0 {
		t.Fatalf("rejected code saved scripts: %+v", scripts)
	}
}

func TestSavingScripts_MissingReturn(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", `local value = "no return"`)
	f.runDue(t)
	f.assertFailure(t, id, "script must return a table")
	f.output(t, id, http.StatusNotFound)
}
