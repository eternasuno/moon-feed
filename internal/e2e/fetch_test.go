package e2e

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/source"
)

func TestFetchOnInterval(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	const jitter = 2 * time.Minute
	f.repo.Jitter = func(time.Duration) time.Duration { return jitter }
	in := feedsGet(t, f, id).Input
	in.Options.FetchIntervalMin = new(60)
	fetchUpdateFeed(t, f, id, in)
	received, release := fetchBlockingUpstream(t, f)
	f.fetch(t)
	select {
	case req := <-received:
		fetchAssertPlainGET(t, req)
	default:
		t.Fatal("initial fetch did not request the upstream feed")
	}

	wantDue := f.clock.Now().Add(60*time.Minute + jitter)
	if state := feedsGet(t, f, id).State; state.NextFetchAt != wantDue.UnixMilli() {
		t.Fatalf("next fetch = %v, want %v", time.UnixMilli(state.NextFetchAt), wantDue)
	}

	restarted := fetchRestartScheduler(f)
	f.clock.Advance(60 * time.Minute)
	fetchAssertNotDue(t, f, restarted, received)
	f.clock.Advance(jitter - time.Millisecond)
	fetchAssertNotDue(t, f, restarted, received)
	f.clock.Advance(time.Millisecond)
	fetchAssertSingleRequest(t, f, restarted, id, received, release)
}

func fetchBlockingUpstream(t *testing.T, f *fixture) (<-chan http.Request, func()) {
	t.Helper()

	received := make(chan http.Request, 4)
	first := make(chan struct{}, 1)
	first <- struct{}{}
	blocked := make(chan struct{})
	release := sync.OnceFunc(func() { close(blocked) })
	f.reader.Client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		select {
		case received <- *r.Clone(r.Context()):
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}

		select {
		case <-first:
		case <-blocked:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}

		if err := r.Context().Err(); err != nil {
			return nil, err
		}

		w := httptest.NewRecorder()
		w.Header().Set("ETag", `"test-feed"`)
		w.Header().Set("Last-Modified", "Tue, 01 Dec 2026 08:00:00 GMT")
		_, _ = fmt.Fprint(w, rssBody("A"))

		return w.Result(), nil
	})
	t.Cleanup(release)

	return received, release
}

func fetchRestartScheduler(f *fixture) *scheduler.Scheduler {
	repo := &feed.Repo{DB: f.db, Clock: f.clock, NewID: f.repo.NewID, Jitter: f.repo.Jitter}

	return &scheduler.Scheduler{
		Repo: repo, Reader: f.scheduler.Reader, Clock: f.clock,
	}
}

func fetchAssertPlainGET(t *testing.T, req http.Request) {
	t.Helper()

	if req.Method != http.MethodGet || req.ContentLength != 0 {
		t.Errorf("request = %s with length %d, want GET with no body", req.Method, req.ContentLength)
	}

	for _, name := range []string{"If-None-Match", "If-Modified-Since", "If-Match", "If-Unmodified-Since", "Range", "If-Range"} {
		if _, set := req.Header[name]; set {
			t.Errorf("full fetch sent %s: %q", name, req.Header.Values(name))
		}
	}
}

func fetchAssertNotDue(t *testing.T, f *fixture, s *scheduler.Scheduler, received <-chan http.Request) {
	t.Helper()

	if err := s.FetchDue(f.ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case req := <-received:
		t.Fatalf("fetched %s before the persisted due time", req.URL)
	default:
	}
}

func fetchAssertSingleRequest(t *testing.T, f *fixture, s *scheduler.Scheduler, id string, received <-chan http.Request, release func()) {
	t.Helper()

	var calls sync.WaitGroup
	defer calls.Wait()
	defer release()
	first := make(chan error, 1)
	calls.Go(func() { first <- s.FetchDue(f.ctx) })
	select {
	case req := <-received:
		fetchAssertPlainGET(t, req)
	case err := <-first:
		t.Fatalf("fetch completed without an upstream request at the due time: %v", err)
	}

	second := make(chan error, 1)
	calls.Go(func() { second <- s.FetchDue(f.ctx) })
	select {
	case req := <-received:
		t.Fatalf("overlapping fetch sent another request to %s", req.URL)
	case err := <-second:
		if err != nil {
			t.Fatal(err)
		}
	}

	release()
	if err := <-first; err != nil {
		t.Fatal(err)
	}

	current, err := s.Repo.Get(f.ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if current.State.LastSuccessAt == nil || *current.State.LastSuccessAt != f.clock.Now().UnixMilli() {
		t.Fatalf("fetch after restart did not commit: %+v", current.State)
	}
}

func TestFetchFailurePreservesItemsAndJobs(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	f.setUpstream(http.StatusOK, rssBody("processed", "pending"))
	f.fetch(t)
	f.runOne(t)
	before := fetchSnapshot(t, f, id)
	fetchAssertMixedBaseline(t, before)
	lastSuccess := feedsGet(t, f, id).State.LastSuccessAt

	f.setUpstream(http.StatusServiceUnavailable, "")
	f.advanceToFetch(t, id)
	f.fetch(t)
	state := viewsListFeed(t, f, id).State
	const message = "upstream returned HTTP 503"
	if state.LastError == nil || !strings.Contains(*state.LastError, message) {
		t.Errorf("expected feed-list error containing %q, got %+v", message, state)
	}

	if !reflect.DeepEqual(state.LastSuccessAt, lastSuccess) {
		t.Error("failed fetch changed last successful fetch time")
	}

	fetchAssertSnapshot(t, before, fetchSnapshot(t, f, id))
}

func TestFetchReconcilesItemsAtomically(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	in := feedsGet(t, f, id).Input
	in.Options.MaxItems = new(3)
	fetchUpdateFeed(t, f, id, in)
	f.setUpstream(http.StatusOK, rssBody("obsolete output", "obsolete job", "B"))
	f.fetch(t)
	f.runOne(t)
	f.setUpstream(http.StatusBadGateway, "")
	f.advanceToFetch(t, id)
	f.fetch(t)
	beforeState := viewsListFeed(t, f, id).State
	if beforeState.LastError == nil {
		t.Fatal("setup did not record the previous fetch error")
	}

	before := fetchSnapshot(t, f, id)
	fetchAssertAtomicBaseline(t, before)
	f.advanceToFetch(t, id)
	fetchRejectCommit(t, f)
	requestCount := len(f.requests())
	f.setUpstream(http.StatusOK, fetchRSS("rejected A", "A", "B", "B", "C", "D"))
	f.fetch(t)
	fetchAssertSnapshot(t, before, fetchSnapshot(t, f, id))
	if got := viewsListFeed(t, f, id).State; !reflect.DeepEqual(got, beforeState) {
		t.Fatalf("failed commit changed fetch state from %+v to %+v", beforeState, got)
	}

	fetchExec(t, f, `DROP TRIGGER fetch_reject_commit`)
	f.setUpstream(http.StatusOK, fetchRSS("A", "A", "B", "B", "C", "D"))
	f.fetch(t)
	if got := len(f.requests()) - requestCount; got != 2 {
		t.Errorf("upstream requests across failure and retry = %d, want 2", got)
	}

	fetchAssertReconciled(t, f, id, before)
}

func TestFetchDispatchRule(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	lifecycleSaveScript(t, f, id, `function process(item) error("processor failed") end`)
	f.setUpstream(http.StatusOK, resultsXBody("2026-11-29T08:00:00Z"))
	f.fetch(t)
	f.runOne(t)

	before := fetchSnapshot(t, f, id)
	fetchAssertKeys(t, before, "X")
	old := before.Items[0]
	if before.Rows[0].Job.ID.Valid || old.Processing {
		t.Fatal("dispatch setup still has a job")
	}

	if old.Output == nil || old.Output.Status != item.StatusFailed || old.Output.Item.Title != "X" {
		t.Fatalf("setup output = %+v, want failed X", old.Output)
	}

	const latestDate = "2026-11-30T08:00:00Z"
	refetch(t, f, id, resultsXBody(latestDate))
	fetchAssertCommitted(t, f, id)

	after := fetchSnapshot(t, f, id)
	fetchAssertKeys(t, after, "X")
	current := after.Items[0]
	if old.ID != current.ID || !reflect.DeepEqual(old.Output, current.Output) {
		t.Error("dispatch changed the tracked item's identity or output")
	}

	if !current.Processing {
		t.Fatal("tracked item is not processing after the retry was queued")
	}

	if input := fetchJobInput(t, after.Rows[0].Job); input.PubDate != latestDate {
		t.Errorf("retry job pubDate = %q, want %q", input.PubDate, latestDate)
	}
	resultsRequireRSS(t, f, id, old.Output.ID, "X")
}

func TestFetchPreservesExistingJob(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	const rss = `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel><title>Upstream</title><item><title>X</title><link>https://example.test/items/X</link>
<content:encoded>Story</content:encoded><guid isPermaLink="false">%s</guid><pubDate>%s</pubDate>
</item></channel></rss>`
	const originalDate = "2026-11-29T08:00:00Z"
	f.setUpstream(http.StatusOK, fmt.Sprintf(rss, "original-guid", originalDate))
	f.fetch(t)
	feedsAssertRowCounts(t, f, 1, 1, 0)
	before := fetchSnapshot(t, f, id)

	refetch(t, f, id, fmt.Sprintf(rss, "updated-guid", "2026-11-30T08:00:00Z"))
	fetchAssertCommitted(t, f, id)
	feedsAssertRowCounts(t, f, 1, 1, 0)
	fetchAssertSnapshot(t, before, fetchSnapshot(t, f, id))

	f.runOne(t)
	feedsAssertRowCounts(t, f, 1, 0, 1)
	want := item.Item{Title: "X", Link: "https://example.test/items/X", Content: "Story", Categories: []string{}, PubDate: originalDate}
	resultsRequireOutput(t, f, id, item.StatusProcessed, want, "")
}

func TestFetchUsesNewRetention(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	in := feedsGet(t, f, id).Input
	in.Options.MaxItems = new(3)
	fetchUpdateFeed(t, f, id, in)
	f.setUpstream(http.StatusOK, rssBody("A", "B", "C"))
	f.fetch(t)
	fetchAssertKeys(t, fetchSnapshot(t, f, id), "A", "B", "C")

	in.Options.MaxItems = new(2)
	fetchUpdateFeed(t, f, id, in)
	fetchAssertKeys(t, fetchSnapshot(t, f, id), "A", "B", "C")
	f.advanceToFetch(t, id)
	f.fetch(t)
	fetchAssertKeys(t, fetchSnapshot(t, f, id), "A", "B")
}

func fetchUpdateFeed(t *testing.T, f *fixture, id string, in feed.Input) {
	t.Helper()

	decodeBody[feed.Feed](t, f.request(t, http.MethodPatch, "/api/feeds/"+id, in), http.StatusOK)
}

func fetchExec(t *testing.T, f *fixture, query string) {
	t.Helper()

	if _, err := f.db.Write.ExecContext(f.ctx, query); err != nil {
		t.Fatal(err)
	}
}

func fetchRejectCommit(t *testing.T, f *fixture) {
	t.Helper()

	fetchExec(t, f, `CREATE TABLE fetch_commit_parent (id TEXT PRIMARY KEY) STRICT`)
	fetchExec(t, f, `CREATE TABLE fetch_commit_child (
		id TEXT PRIMARY KEY REFERENCES fetch_commit_parent(id) DEFERRABLE INITIALLY DEFERRED
	) STRICT`)
	fetchExec(t, f, `CREATE TRIGGER fetch_reject_commit AFTER UPDATE ON feed_state
		BEGIN INSERT INTO fetch_commit_child (id) VALUES (NEW.id); END`)
}

type fetchJob struct {
	ID      sql.NullString
	Input   sql.NullString
	Claimed sql.NullInt64
	Created sql.NullInt64
}

type fetchRow struct {
	Key string
	Job fetchJob
}

type fetchSavedItems struct {
	Items []feed.TrackedItem
	Rows  []fetchRow
}

func fetchSnapshot(t *testing.T, f *fixture, id string) fetchSavedItems {
	t.Helper()

	items := lifecycleItems(t, f, id)
	rows, err := f.db.Read.QueryContext(f.ctx, `SELECT t.dedup_key, j.id, j.input_json, j.claimed_at, j.created_at
		FROM tracked_items AS t LEFT JOIN jobs AS j ON j.tracked_item_id = t.id
		WHERE t.feed_id = ? ORDER BY t.position, t.id`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()

	var saved []fetchRow
	for rows.Next() {
		var row fetchRow
		if err := rows.Scan(&row.Key, &row.Job.ID, &row.Job.Input, &row.Job.Claimed, &row.Job.Created); err != nil {
			t.Fatal(err)
		}

		saved = append(saved, row)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return fetchSavedItems{Items: items, Rows: saved}
}

func fetchAssertSnapshot(t *testing.T, want, got fetchSavedItems) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fetch changed saved items or jobs: before=%+v after=%+v", want, got)
	}
}

func fetchAssertKeys(t *testing.T, saved fetchSavedItems, titles ...string) {
	t.Helper()

	if len(saved.Rows) != len(titles) || len(saved.Items) != len(titles) {
		t.Fatalf("saved items = %+v, want titles %v", saved, titles)
	}

	for position, title := range titles {
		want := source.NewEntry(item.Item{Link: "https://example.test/items/" + url.PathEscape(title), Title: title}).Key
		if saved.Rows[position].Key != want || saved.Items[position].Position != position {
			t.Errorf("tracked item %d = key %q, position %d, want %q at %d",
				position, saved.Rows[position].Key, saved.Items[position].Position, want, position)
		}
	}
}

func fetchAssertJobTitle(t *testing.T, job fetchJob, title string) {
	t.Helper()

	if input := fetchJobInput(t, job); input.Title != title {
		t.Errorf("job title = %q, want %q", input.Title, title)
	}
}

func fetchJobInput(t *testing.T, job fetchJob) item.Item {
	t.Helper()

	var input item.Item
	if !job.ID.Valid || !job.Input.Valid {
		t.Fatalf("missing job: %+v", job)
	}

	if err := json.Unmarshal([]byte(job.Input.String), &input); err != nil {
		t.Fatal(err)
	}

	return input
}

func fetchAssertMixedBaseline(t *testing.T, saved fetchSavedItems) {
	t.Helper()

	fetchAssertKeys(t, saved, "processed", "pending")
	if got := saved.Items[0].Output; got == nil || got.Status != item.StatusProcessed {
		t.Fatalf("expected a processed output before the failed fetch, got %+v", got)
	}

	fetchAssertJobTitle(t, saved.Rows[1].Job, "pending")
}

func fetchAssertAtomicBaseline(t *testing.T, saved fetchSavedItems) {
	t.Helper()

	fetchAssertKeys(t, saved, "obsolete output", "obsolete job", "B")
	if got := saved.Items[0].Output; got == nil || got.Status != item.StatusProcessed {
		t.Fatalf("expected an obsolete processed output, got %+v", got)
	}

	fetchAssertJobTitle(t, saved.Rows[1].Job, "obsolete job")
	fetchAssertJobTitle(t, saved.Rows[2].Job, "B")
}

func fetchAssertReconciled(t *testing.T, f *fixture, id string, before fetchSavedItems) {
	t.Helper()

	after := fetchSnapshot(t, f, id)
	fetchAssertKeys(t, after, "A", "B", "C")
	fetchAssertJobTitle(t, after.Rows[0].Job, "A")
	fetchAssertJobTitle(t, after.Rows[2].Job, "C")
	if after.Items[1].ID != before.Items[2].ID || after.Rows[1].Job != before.Rows[2].Job {
		t.Error("retained item B or its job was replaced")
	}

	feedsAssertRowCounts(t, f, 3, 3, 0)
	fetchAssertCommitted(t, f, id)
}

func fetchAssertCommitted(t *testing.T, f *fixture, id string) {
	t.Helper()

	state := viewsListFeed(t, f, id).State
	if state.LastError != nil || state.LastSuccessAt == nil || *state.LastSuccessAt != f.clock.Now().UnixMilli() {
		t.Fatalf("fetch did not record success and clear error: %+v", state)
	}
}

func fetchRSS(firstTitle string, keys ...string) string {
	var body strings.Builder
	body.WriteString(`<rss version="2.0"><channel><title>Upstream</title><description>Test feed</description><link>https://example.test/</link>`)
	for i, key := range keys {
		title := key
		if i == 0 {
			title = firstTitle
		}

		published := time.Date(2026, time.November, 1+i, 8, 0, 0, 0, time.UTC)
		fmt.Fprintf(&body, `<item><title>%s</title><link>https://example.test/items/%s</link><pubDate>%s</pubDate></item>`, title, key, published.Format(time.RFC1123))
	}

	body.WriteString(`</channel></rss>`)

	return body.String()
}
