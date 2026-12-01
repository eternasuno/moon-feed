package e2e

import (
	"encoding/xml"
	"html"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmcdole/gofeed"

	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/trial"
)

func TestViewsDerivedStatus(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	viewsSaveProcessor(t, f, id, `function process(it) error("cannot process " .. it.title) end`)
	f.setUpstream(http.StatusOK, rssBody("B"))
	f.fetch(t)
	f.runOne(t)

	f.setUpstream(http.StatusGatewayTimeout, "upstream timed out")
	f.advanceToFetch(t, id)
	f.fetch(t)
	timedOut := viewsListFeed(t, f, id)
	if timedOut.State.LastError == nil || !strings.Contains(*timedOut.State.LastError, "HTTP 504") {
		t.Fatalf("feed list after timeout has fetch error %v, want upstream HTTP 504", timedOut.State.LastError)
	}

	before := viewsFailedB(t, f, id, false)
	if !strings.Contains(*before.Output.Error, "cannot process B") {
		t.Fatalf("initial processing error = %q, want cannot process B", *before.Output.Error)
	}

	f.setUpstream(http.StatusOK, rssBody("B"))
	f.advanceToFetch(t, id)
	f.fetch(t)
	recovered := viewsListFeed(t, f, id)
	if recovered.State.LastError != nil || !recovered.HasFailed || recovered.Processing != 1 {
		t.Errorf("feed list after recovery = %+v, want cleared fetch error, failed marker and one processing item", recovered.Feed)
	}

	processing := viewsFailedB(t, f, id, true)
	if processing.ID != before.ID || processing.Output.ID != before.Output.ID {
		t.Errorf("retry replaced B: before = %+v, during retry = %+v", before, processing)
	}

	viewsSaveProcessor(t, f, id, `function process(it) error("latest error for " .. it.title) end`)
	f.runOne(t)
	waiting := viewsFailedB(t, f, id, false)
	if !strings.Contains(*waiting.Output.Error, "latest error for B") {
		t.Errorf("failed B without a job has error %q, want latest error", *waiting.Output.Error)
	}
}

func TestViewsTrialDraft(t *testing.T) {
	const saved = `function process(it) it.title = "Saved " .. it.title; return it end`
	const draft = `function process(it, ctx)
		ctx.log("Trying " .. it.title)
		if it.title == "First" then error("draft failed for First") end
		it.title = "Draft " .. it.title
		return it
	end`
	f := newFixture(t)
	id := f.createFeed(t)
	viewsSaveProcessor(t, f, id, saved)
	f.fetch(t)
	f.runOne(t)

	before := viewsListFeed(t, f, id).Feed
	items := viewsItems(t, f, id)
	requests := len(f.requests())
	f.setUpstream(http.StatusOK, rssBody("Third", "First", "Second", "Fourth"))
	samples := viewsTrialSamples(t, f, id)
	for _, sample := range samples {
		viewsRunSample(t, f, id, draft, sample)
	}

	viewsTrialFetchError(t, f, id)
	if got := len(f.requests()) - requests; got != 2 {
		t.Errorf("trial made %d upstream requests, want one successful and one failing ad hoc fetch", got)
	}

	viewsAssertTrialUnchanged(t, f, before, items, saved)
	viewsAssertNextScheduledFetch(t, f, id)
}

func TestViewsOutputRSS(t *testing.T) {
	f := newFixture(t)
	channel := source.Channel{
		Title: "Curated news", Description: "Selected stories", Link: "https://curated.example/",
		Language: "fr", Image: "https://curated.example/icon.png",
	}
	in := feed.Input{Name: "Curated", Source: source.Source{Kind: source.KindRSSURL, Value: f.upstream.URL}, Channel: channel}
	created := f.request(t, http.MethodPost, "/api/feeds", in)
	id := decodeBody[viewsFeedResponse](t, created, http.StatusCreated).ID
	url := viewsListFeed(t, f, id).FeedURL

	f.setUpstream(http.StatusOK, viewsUpstreamRSS("No script"))
	f.fetch(t)
	f.runOne(t)
	withoutScript := viewsParseRSS(t, viewsPublicRSS(t, f, url, ""))
	if len(withoutScript.Items) != 1 || withoutScript.Items[0].Title != "No script" {
		t.Fatalf("RSS without a processor: want one entry titled No script, got %+v", withoutScript.Items)
	}

	viewsAssertPubDate(t, withoutScript.Items[0], viewsPublication)
	viewsPrepareMixedOutputs(t, f, id)
	outputs := viewsMixedOutputs(t, f, id)

	response := viewsPublicRSS(t, f, url, "")
	parsed := viewsParseRSS(t, response)
	viewsAssertChannel(t, parsed, channel)
	viewsAssertRSSEntries(t, parsed, outputs)
	viewsAssertXMLGUIDs(t, response.Body.Bytes(), outputs)
	viewsAssertNotModified(t, f, url, response.Header().Get("ETag"))
	if got := viewsMixedOutputs(t, f, id); !reflect.DeepEqual(got, outputs) {
		t.Errorf("outputs changed after rendering RSS: before = %+v, after = %+v", outputs, got)
	}
}

type viewsFeedResponse struct {
	feed.Feed
	FeedURL string `json:"feed_url"`
}

func viewsListFeed(t *testing.T, f *fixture, id string) viewsFeedResponse {
	t.Helper()

	response := f.request(t, http.MethodGet, "/api/feeds", nil)
	feeds := decodeBody[[]viewsFeedResponse](t, response, http.StatusOK)
	if len(feeds) != 1 || feeds[0].ID != id {
		t.Fatalf("feed list = %+v, want only feed %s", feeds, id)
	}

	return feeds[0]
}

func viewsItems(t *testing.T, f *fixture, id string) []feed.TrackedItem {
	t.Helper()

	response := f.request(t, http.MethodGet, "/api/feeds/"+id+"/items", nil)

	return decodeBody[[]feed.TrackedItem](t, response, http.StatusOK)
}

func viewsSaveProcessor(t *testing.T, f *fixture, id, code string) {
	t.Helper()

	response := f.request(t, http.MethodPut, "/api/feeds/"+id+"/processor", map[string]string{"code": code})
	decodeBody[map[string]string](t, response, http.StatusOK)
}

func viewsFailedB(t *testing.T, f *fixture, id string, processing bool) feed.TrackedItem {
	t.Helper()

	rows := viewsItems(t, f, id)
	if len(rows) != 1 || rows[0].Output == nil {
		t.Fatalf("items = %+v, want one tracked item with output", rows)
	}

	row := rows[0]
	out := row.Output
	if row.Processing != processing || out.Item.Title != "B" || out.Status != item.StatusFailed {
		t.Fatalf("item details = %+v and output = %+v, want failed B with processing = %t", row, out, processing)
	}

	if out.Error == nil || *out.Error == "" {
		t.Fatal("failed B has no processing error")
	}

	return row
}

func viewsTrialSamples(t *testing.T, f *fixture, id string) []item.Item {
	t.Helper()

	response := f.request(t, http.MethodPost, "/api/feeds/"+id+"/trial/samples", nil)
	result := decodeBody[struct {
		Items []item.Item `json:"items"`
	}](t, response, http.StatusOK)
	var titles []string
	for _, sample := range result.Items {
		titles = append(titles, sample.Title)
	}

	if want := []string{"Third", "First", "Second"}; !slices.Equal(titles, want) {
		t.Fatalf("trial sample titles = %v, want %v", titles, want)
	}

	return result.Items
}

func viewsRunSample(t *testing.T, f *fixture, id, code string, sample item.Item) {
	t.Helper()

	input := struct {
		Code string    `json:"code"`
		Item item.Item `json:"item"`
	}{Code: code, Item: sample}
	response := f.request(t, http.MethodPost, "/api/feeds/"+id+"/trial/run", input)
	result := decodeBody[trial.Outcome](t, response, http.StatusOK)
	if want := []string{"Trying " + sample.Title}; !slices.Equal(result.Logs, want) {
		t.Errorf("trial logs for %q = %v, want %v", sample.Title, result.Logs, want)
	}

	if sample.Title == "First" {
		if result.Status != item.StatusFailed || result.Error == nil || !strings.Contains(*result.Error, "draft failed for First") {
			t.Errorf("trial for %q = %s, want failed outcome with draft error", sample.Title, response.Body.String())
		}

		if !reflect.DeepEqual(result.Output, &sample) {
			t.Errorf("failed trial output = %+v, want original item %+v", result.Output, sample)
		}

		return
	}

	want := sample
	want.Title = "Draft " + sample.Title
	if result.Status != item.StatusProcessed || result.Error != nil || !reflect.DeepEqual(result.Output, &want) {
		t.Errorf("trial for %q = %s, want processed output %+v", sample.Title, response.Body.String(), want)
	}
}

func viewsTrialFetchError(t *testing.T, f *fixture, id string) {
	t.Helper()

	f.setUpstream(http.StatusServiceUnavailable, "unavailable")
	response := f.request(t, http.MethodPost, "/api/feeds/"+id+"/trial/samples", nil)
	result := decodeBody[struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}](t, response, http.StatusUnprocessableEntity)
	if result.Error.Code != "upstream" || !strings.Contains(result.Error.Message, "HTTP 503") {
		t.Errorf("ad hoc fetch error = %+v, want upstream HTTP 503", result.Error)
	}
}

func viewsAssertTrialUnchanged(t *testing.T, f *fixture, before feed.Feed, items []feed.TrackedItem, saved string) {
	t.Helper()

	if got := viewsListFeed(t, f, before.ID).Feed; !reflect.DeepEqual(got, before) {
		t.Errorf("trial changed feed or fetch state: before = %+v, after = %+v", before, got)
	}

	if got := viewsItems(t, f, before.ID); !reflect.DeepEqual(got, items) {
		t.Errorf("trial changed tracked items, jobs or outputs: before = %+v, after = %+v", items, got)
	}

	response := f.request(t, http.MethodGet, "/api/feeds/"+before.ID+"/processor", nil)
	if got := decodeBody[map[string]string](t, response, http.StatusOK)["code"]; got != saved {
		t.Errorf("processor after trial = %q, want saved code %q", got, saved)
	}
}

func viewsAssertNextScheduledFetch(t *testing.T, f *fixture, id string) {
	t.Helper()

	f.setUpstream(http.StatusOK, rssBody("Scheduled"))
	requests := len(f.requests())
	f.fetch(t)
	if got := len(f.requests()); got != requests {
		t.Fatalf("scheduler fetched early: request count = %d, want %d", got, requests)
	}

	f.advanceToFetch(t, id)
	f.fetch(t)
	f.runOne(t)
	rows := viewsItems(t, f, id)
	if len(rows) != 1 || rows[0].Output == nil {
		t.Fatalf("scheduled fetch items = %+v, want one processed item", rows)
	}

	out := rows[0].Output
	if out.Item.Title != "Saved Scheduled" || out.Status != item.StatusProcessed || rows[0].Processing {
		t.Errorf("scheduled fetch output = %+v, want processed item from saved code", out)
	}
}

const viewsPublication = "2026-11-30T15:04:05Z"

func viewsUpstreamRSS(titles ...string) string {
	var body strings.Builder
	for _, part := range strings.SplitAfter(rssBody(titles...), "</item>") {
		if !strings.HasSuffix(part, "</item>") {
			body.WriteString(part)

			break
		}

		body.WriteString(strings.TrimSuffix(part, "</item>"))
		body.WriteString("<description>Upstream description</description>")
		if !strings.Contains(part, "<title>E</title>") {
			body.WriteString("<pubDate>Mon, 30 Nov 2026 15:04:05 +0000</pubDate>")
		}

		body.WriteString("</item>")
	}

	return body.String()
}

func viewsPrepareMixedOutputs(t *testing.T, f *fixture, id string) {
	t.Helper()

	viewsSaveProcessor(t, f, id, `function process(it)
		if it.title == "C" then return nil end
		if it.title == "B" or it.title == "E" then error("failed <" .. it.title .. ">") end
		return it
	end`)
	f.setUpstream(http.StatusOK, viewsUpstreamRSS("A", "B", "C", "E"))
	f.advanceToFetch(t, id)
	f.fetch(t)
	for range 4 {
		f.runOne(t)
	}

	viewsSaveProcessor(t, f, id, `function process(it) error("latest failure <" .. it.title .. ">") end`)
	f.setUpstream(http.StatusOK, viewsUpstreamRSS("B", "C", "E", "D", "A"))
	f.advanceToFetch(t, id)
	f.fetch(t)
	f.runOne(t) // Complete B's retry while E's retry and D's first job remain queued.
}

func viewsMixedOutputs(t *testing.T, f *fixture, id string) []feed.Output {
	t.Helper()

	rows := viewsItems(t, f, id)
	want := []struct {
		title      string
		status     item.Status
		processing bool
	}{
		{title: "B", status: item.StatusFailed},
		{title: "C", status: item.StatusFiltered},
		{title: "E", status: item.StatusFailed, processing: true},
		{title: "D", processing: true},
		{title: "A", status: item.StatusProcessed},
	}
	if len(rows) != len(want) {
		t.Fatalf("tracked rows = %+v, want %d rows", rows, len(want))
	}

	var outputs []feed.Output
	for i, expected := range want {
		out := viewsAssertTrackedRow(t, rows[i], expected.title, expected.status, expected.processing)
		if expected.status == item.StatusProcessed || expected.status == item.StatusFailed {
			outputs = append(outputs, *out)
		}
	}

	return outputs
}

func viewsAssertTrackedRow(t *testing.T, row feed.TrackedItem, title string, status item.Status, processing bool) *feed.Output {
	t.Helper()

	if row.Processing != processing {
		t.Errorf("processing for %s = %t, want %t", title, row.Processing, processing)
	}

	if status == "" {
		if row.Output != nil {
			t.Errorf("job-only item has output %+v", row.Output)
		}

		return nil
	}

	out := row.Output
	if out == nil || out.Item.Title != title || out.Status != status || out.ID == "" {
		t.Fatalf("tracked output = %+v, want %s %s with an output ID", out, status, title)
	}

	if out.Item.Description != "Upstream description" {
		t.Errorf("stored description for %s = %q, want upstream description", title, out.Item.Description)
	}

	if status == item.StatusFailed {
		wantError := "failed <E>"
		if title == "B" {
			wantError = "latest failure <B>"
		}

		if out.Error == nil || !strings.Contains(*out.Error, wantError) {
			t.Fatalf("stored error for %s is missing %q: %+v", title, wantError, out)
		}
	}

	return out
}

func viewsPublicRSS(t *testing.T, f *fixture, url, etag string) *httptest.ResponseRecorder {
	t.Helper()

	if url == "" {
		t.Fatal("feed API returned no public RSS URL")
	}

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}

	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)

	return response
}

func viewsParseRSS(t *testing.T, response *httptest.ResponseRecorder) *gofeed.Feed {
	t.Helper()

	if response.Code != http.StatusOK {
		t.Fatalf("public RSS response = %d: %s", response.Code, response.Body.String())
	}

	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/rss+xml") {
		t.Errorf("RSS content type = %q, want application/rss+xml", got)
	}

	parsed, err := gofeed.NewParser().ParseString(response.Body.String())
	if err != nil {
		t.Fatalf("parse public RSS: %v", err)
	}

	return parsed
}

func viewsAssertChannel(t *testing.T, parsed *gofeed.Feed, channel source.Channel) {
	t.Helper()

	if parsed.FeedType != "rss" || parsed.FeedVersion != "2.0" {
		t.Errorf("feed format = %s %s, want rss 2.0", parsed.FeedType, parsed.FeedVersion)
	}

	var image string
	if parsed.Image != nil {
		image = parsed.Image.URL
	}

	got := source.Channel{
		Title: parsed.Title, Description: parsed.Description, Link: parsed.Link, Language: parsed.Language, Image: image,
	}
	if got != channel {
		t.Errorf("RSS channel = %+v, want %+v", got, channel)
	}
}

func viewsAssertRSSEntries(t *testing.T, parsed *gofeed.Feed, outputs []feed.Output) {
	t.Helper()

	if len(parsed.Items) != len(outputs) {
		t.Fatalf("RSS item count = %d, want %d", len(parsed.Items), len(outputs))
	}

	for i, out := range outputs {
		entry := parsed.Items[i]
		if entry.Title != out.Item.Title || entry.GUID != out.ID {
			t.Errorf("RSS item %d = %q (GUID %q), want %q (GUID %q)", i, entry.Title, entry.GUID, out.Item.Title, out.ID)
		}

		wantDescription := out.Item.Description
		if out.Status == item.StatusFailed {
			wantDescription = "[Moonfeed] Processing failed: " + html.EscapeString(*out.Error) + "<br><br>" + wantDescription
		}

		if entry.Description != wantDescription {
			t.Errorf("RSS description of %q = %q, want %q", out.Item.Title, entry.Description, wantDescription)
		}

		viewsAssertOutputPubDate(t, entry, out)
	}
}

func viewsAssertOutputPubDate(t *testing.T, entry *gofeed.Item, output feed.Output) {
	t.Helper()

	storedDate := viewsPublication
	if output.Item.Title == "E" {
		storedDate = ""
	}

	if output.Item.PubDate != storedDate {
		t.Errorf("stored publication date of %s = %q, want %q", output.Item.Title, output.Item.PubDate, storedDate)
	}

	want := storedDate
	if want == "" {
		want = time.UnixMilli(output.CreatedAt).UTC().Format(time.RFC3339)
	}

	viewsAssertPubDate(t, entry, want)
}

func viewsAssertPubDate(t *testing.T, entry *gofeed.Item, want string) {
	t.Helper()

	if entry.PublishedParsed == nil || entry.PublishedParsed.UTC().Format(time.RFC3339) != want {
		t.Errorf("RSS publication date of %q = %q, want %s", entry.Title, entry.Published, want)
	}
}

func viewsAssertXMLGUIDs(t *testing.T, body []byte, outputs []feed.Output) {
	t.Helper()

	var doc struct {
		GUIDs []struct {
			ID          string `xml:",chardata"`
			IsPermaLink string `xml:"isPermaLink,attr"`
		} `xml:"channel>item>guid"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		t.Fatalf("decode RSS GUID attributes: %v", err)
	}

	if len(doc.GUIDs) != len(outputs) {
		t.Fatalf("RSS GUID count = %d, want %d", len(doc.GUIDs), len(outputs))
	}

	for i, guid := range doc.GUIDs {
		if guid.ID != outputs[i].ID || guid.IsPermaLink != "false" {
			t.Errorf("RSS GUID %d = %+v, want output ID %q with isPermaLink=false", i, guid, outputs[i].ID)
		}
	}
}

func viewsAssertNotModified(t *testing.T, f *fixture, url, etag string) {
	t.Helper()

	if etag == "" {
		t.Fatal("RSS response is missing ETag")
	}

	response := viewsPublicRSS(t, f, url, etag)
	if response.Code != http.StatusNotModified || response.Body.Len() != 0 || response.Header().Get("ETag") != etag {
		t.Errorf("conditional RSS response = %d, body %q, ETag %q, want 304 with empty body and ETag %q",
			response.Code, response.Body.String(), response.Header().Get("ETag"), etag)
	}
}
