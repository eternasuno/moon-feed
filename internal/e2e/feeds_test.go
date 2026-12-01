package e2e

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/mmcdole/gofeed"
)

type feedsResponse struct {
	feed.Feed
	FeedURL string `json:"feed_url"`
}

const feedsUpstreamRSS = `<rss version="2.0"><channel>
  <title>Upstream title</title><description>Upstream description</description>
  <link>https://upstream.example/</link><language>fr</language>
  <image><url>https://upstream.example/logo.png</url><title>Upstream title</title><link>https://upstream.example/</link></image>
  <item><title>Replacement</title><link>https://upstream.example/replacement</link></item>
</channel></rss>`

func TestFeedsReadUpstreamChannel(t *testing.T) {
	f, before, items := feedsWithPendingJobAndOutput(t)
	var pendingID string
	for _, tracked := range items {
		if tracked.Processing {
			pendingID = tracked.ID
		}
	}

	job := feedsJobFor(t, f, pendingID)
	f.clock.Advance(time.Second)
	f.setUpstream(http.StatusOK, feedsUpstreamRSS)
	w := f.request(t, http.MethodPost, "/api/upstream-info", before.Source)
	got := decodeBody[map[string]string](t, w, http.StatusOK)
	want := map[string]string{
		"title": "Upstream title", "description": "Upstream description",
		"link": "https://upstream.example/", "language": "fr", "image": "https://upstream.example/logo.png",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("upstream info = %#v, want %#v", got, want)
	}

	feedsAssertUpstreamRequests(t, f, "/", "/", "/")
	if current := feedsGet(t, f, before.ID); !reflect.DeepEqual(current, before) {
		t.Errorf("feed after reading upstream = %+v, want %+v", current, before)
	}

	if current := feedsItems(t, f, before.ID); !reflect.DeepEqual(current, items) {
		t.Errorf("tracked items after reading upstream = %+v, want %+v", current, items)
	}

	feedsAssertRowCounts(t, f, 2, 1, 1)
	if current := feedsJobFor(t, f, pendingID); current != job {
		t.Errorf("pending job after reading upstream = %+v, want %+v", current, job)
	}
}

func TestFeedsAdd(t *testing.T) {
	f := newFixture(t)
	f.setUpstream(http.StatusOK, rssBody("Validation only"))
	input := feedsInput(f)
	now := f.clock.Now().UnixMilli()
	w := f.request(t, http.MethodPost, "/api/feeds", input)
	created := decodeBody[feedsResponse](t, w, http.StatusCreated)
	outputURL, err := url.Parse(created.FeedURL)
	if err != nil || !outputURL.IsAbs() || outputURL.Host == "" || created.ID == "" || outputURL.Path != "/feeds/"+created.ID+".xml" {
		t.Fatalf("created feed id = %q, output URL = %q (parse error %v)", created.ID, created.FeedURL, err)
	}

	feedsAssertUpstreamRequests(t, f, "/")
	feedsAssertRowCounts(t, f, 0, 0, 0)
	saved := feedsGet(t, f, created.ID)
	if saved.FeedURL != created.FeedURL || saved.State != (feed.State{NextFetchAt: now}) || !reflect.DeepEqual(saved.Input, input) {
		t.Fatalf("saved feed = %+v, want input %+v, output URL %q and first fetch due at %d", saved, input, created.FeedURL, now)
	}

	f.setUpstream(http.StatusOK, rssBody("First scheduled item"))
	f.fetch(t)
	feedsAssertUpstreamRequests(t, f, "/", "/")
	feedsAssertRowCounts(t, f, 1, 1, 0)
	f.runOne(t)
	feedsAssertRSS(t, f, created.FeedURL, input.Channel, "First scheduled item")
}

func TestFeedsRejectUnavailableUpstream(t *testing.T) {
	f := newFixture(t)
	f.setUpstream(http.StatusServiceUnavailable, "unavailable")
	w := f.request(t, http.MethodPost, "/api/feeds", feedsInput(f))
	got := decodeBody[struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}](t, w, http.StatusUnprocessableEntity)
	if got.Error.Code != apperr.CodeUpstream || got.Error.Message != "upstream returned HTTP 503" {
		t.Errorf("create feed error = %+v, want upstream error explaining HTTP 503", got.Error)
	}

	feedsAssertUpstreamRequests(t, f, "/")
	var saved int
	if err := f.db.Read.QueryRowContext(f.ctx, `SELECT count(*) FROM feeds`).Scan(&saved); err != nil {
		t.Fatalf("count saved feeds after rejection: %v", err)
	}

	if saved != 0 {
		t.Errorf("saved feeds after rejection = %d, want none", saved)
	}

	feedsAssertRowCounts(t, f, 0, 0, 0)
}

func TestFeedsEdit(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	original := feedsGet(t, f, id)
	input := feedsInput(f)
	updated := feedsUpdate(t, f, original, input)
	feedsAssertRSS(t, f, updated.FeedURL, input.Channel)

	f.fetch(t)
	f.runOne(t)
	feedsAssertRSS(t, f, updated.FeedURL, input.Channel, "A")
	feedsAssertUpstreamRequests(t, f, "/", "/")

	input.Source.Value += "/replacement"
	f.clock.Advance(time.Second)
	f.setUpstream(http.StatusOK, feedsUpstreamRSS)
	updated = feedsUpdate(t, f, original, input)
	feedsAssertRSS(t, f, updated.FeedURL, input.Channel, "A")
	feedsAssertUpstreamRequests(t, f, "/", "/")
	f.advanceToFetch(t, id)
	f.fetch(t)
	f.runOne(t)
	feedsAssertUpstreamRequests(t, f, "/", "/", "/replacement")
	feedsAssertRSS(t, f, updated.FeedURL, input.Channel, "Replacement")

	w := f.request(t, http.MethodPost, "/api/upstream-info", input.Source)
	input.Channel = decodeBody[source.Channel](t, w, http.StatusOK)
	if input.Channel.Title != "Upstream title" {
		t.Fatalf("refilled channel title = %q, want Upstream title", input.Channel.Title)
	}

	feedsAssertUpstreamRequests(t, f, "/", "/", "/replacement", "/replacement")
	feedsAssertRSS(t, f, updated.FeedURL, updated.Channel, "Replacement")
	updated = feedsUpdate(t, f, original, input)
	feedsAssertRSS(t, f, updated.FeedURL, input.Channel, "Replacement")
}

func TestFeedsDelete(t *testing.T) {
	f, saved, items := feedsWithPendingJobAndOutput(t)
	feedsAssertRSS(t, f, saved.FeedURL, saved.Channel, feedsProcessedTitle(items))
	w := f.request(t, http.MethodDelete, "/api/feeds/"+saved.ID, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete feed status = %d, want 204: %s", w.Code, w.Body.String())
	}

	feedsAssertRowCounts(t, f, 0, 0, 0)
	w = f.request(t, http.MethodGet, "/api/feeds/"+saved.ID, nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("get deleted feed status = %d, want 404: %s", w.Code, w.Body.String())
	}

	w = feedsPublicRSS(t, f, saved.FeedURL)
	if w.Code != http.StatusNotFound {
		t.Errorf("deleted feed RSS status = %d, want 404: %s", w.Code, w.Body.String())
	}
}

func feedsInput(f *fixture) feed.Input {
	return feed.Input{
		Name:   "Test feed",
		Source: source.Source{Kind: source.KindRSSURL, Value: f.upstream.URL},
		Channel: source.Channel{
			Title: "My title", Description: "My description", Link: "https://reader.example/",
			Language: "de", Image: "https://reader.example/channel.png",
		},
	}
}

func feedsGet(t *testing.T, f *fixture, id string) feedsResponse {
	t.Helper()

	w := f.request(t, http.MethodGet, "/api/feeds/"+id, nil)

	return decodeBody[feedsResponse](t, w, http.StatusOK)
}

func feedsUpdate(t *testing.T, f *fixture, original feedsResponse, input feed.Input) feedsResponse {
	t.Helper()

	w := f.request(t, http.MethodPatch, "/api/feeds/"+original.ID, input)
	updated := decodeBody[feedsResponse](t, w, http.StatusOK)
	if updated.FeedURL != original.FeedURL || !reflect.DeepEqual(updated.Input, input) {
		t.Fatalf("updated feed = %+v, want input %+v and unchanged output URL %q", updated, input, original.FeedURL)
	}

	if saved := feedsGet(t, f, original.ID); !reflect.DeepEqual(saved, updated) {
		t.Fatalf("saved edit = %+v, want %+v", saved, updated)
	}

	return updated
}

func feedsItems(t *testing.T, f *fixture, id string) []feed.TrackedItem {
	t.Helper()

	items, err := f.repo.Items(f.ctx, id)
	if err != nil {
		t.Fatalf("read tracked items for feed %s: %v", id, err)
	}

	return items
}

func feedsWithPendingJobAndOutput(t *testing.T) (*fixture, feedsResponse, []feed.TrackedItem) {
	t.Helper()

	f := newFixture(t)
	f.setUpstream(http.StatusOK, rssBody("First", "Second"))
	id := f.createFeed(t)
	f.fetch(t)
	f.runOne(t)
	feedsAssertRowCounts(t, f, 2, 1, 1)
	items := feedsItems(t, f, id)
	if len(items) != 2 || feedsProcessedTitle(items) == "" {
		t.Fatalf("expected two tracked items and a processed output, got %+v", items)
	}

	return f, feedsGet(t, f, id), items
}

func feedsProcessedTitle(items []feed.TrackedItem) string {
	for _, tracked := range items {
		if tracked.Output != nil && tracked.Output.Status == item.StatusProcessed {
			return tracked.Output.Item.Title
		}
	}

	return ""
}

type feedsJob struct {
	ID        string
	Input     string
	ClaimedAt sql.NullInt64
	CreatedAt int64
}

func feedsJobFor(t *testing.T, f *fixture, trackedID string) feedsJob {
	t.Helper()

	var job feedsJob
	row := f.db.Read.QueryRowContext(f.ctx, `SELECT id, input_json, claimed_at, created_at FROM jobs WHERE tracked_item_id = ?`, trackedID)
	if err := row.Scan(&job.ID, &job.Input, &job.ClaimedAt, &job.CreatedAt); err != nil {
		t.Fatalf("read job for tracked item %s: %v", trackedID, err)
	}

	return job
}

func feedsAssertRowCounts(t *testing.T, f *fixture, tracked, jobs, output int) {
	t.Helper()

	var gotTracked, gotJobs, gotOutput int
	row := f.db.Read.QueryRowContext(f.ctx, `SELECT
		(SELECT count(*) FROM tracked_items), (SELECT count(*) FROM jobs), (SELECT count(*) FROM output_items)`)
	if err := row.Scan(&gotTracked, &gotJobs, &gotOutput); err != nil {
		t.Fatalf("count tracked items, jobs and output items: %v", err)
	}

	if gotTracked != tracked || gotJobs != jobs || gotOutput != output {
		t.Fatalf("row counts (tracked, jobs, output) = (%d, %d, %d), want (%d, %d, %d)", gotTracked, gotJobs, gotOutput, tracked, jobs, output)
	}
}

func feedsAssertUpstreamRequests(t *testing.T, f *fixture, paths ...string) {
	t.Helper()

	requests := f.requests()
	if len(requests) != len(paths) {
		t.Fatalf("upstream request count = %d, want %d", len(requests), len(paths))
	}

	for i, req := range requests {
		if req.Method != http.MethodGet || req.URL.Path != paths[i] {
			t.Errorf("upstream request %d = %s %s, want GET %s", i+1, req.Method, req.URL.Path, paths[i])
		}
	}
}

func feedsPublicRSS(t *testing.T, f *fixture, outputURL string) *httptest.ResponseRecorder {
	t.Helper()

	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, outputURL, nil)
	f.handler.ServeHTTP(w, r)

	return w
}

func feedsAssertRSS(t *testing.T, f *fixture, outputURL string, channel source.Channel, titles ...string) {
	t.Helper()

	w := feedsPublicRSS(t, f, outputURL)
	if w.Code != http.StatusOK {
		t.Fatalf("public RSS status = %d, want 200: %s", w.Code, w.Body.String())
	}

	parsed, err := gofeed.NewParser().Parse(w.Body)
	if err != nil {
		t.Fatalf("parse public RSS: %v", err)
	}

	actual := source.Channel{
		Title: parsed.Title, Description: parsed.Description, Link: parsed.Link, Language: parsed.Language,
	}
	if parsed.Image != nil {
		actual.Image = parsed.Image.URL
	}

	if actual != channel {
		t.Errorf("public RSS channel = %+v, want %+v", actual, channel)
	}

	if len(parsed.Items) != len(titles) {
		t.Fatalf("public RSS item count = %d, want %d", len(parsed.Items), len(titles))
	}

	for i, entry := range parsed.Items {
		if entry.Title != titles[i] {
			t.Errorf("public RSS item %d title = %q, want %q", i+1, entry.Title, titles[i])
		}
	}
}
