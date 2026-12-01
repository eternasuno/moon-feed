package e2e

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/store"
)

func TestFetchOnInterval(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	const jitter = 2 * time.Minute
	f.repo.Jitter = func(time.Duration) time.Duration { return jitter }
	in := fetchFeed(t, f, id).Input
	in.Options.FetchIntervalMin = new(60)
	requests, release := fetchBlockingUpstream(t)
	in.Source.Value = requests.url
	fetchUpdateFeed(t, f, id, in)
	f.fetch(t)
	select {
	case req := <-requests.received:
		fetchAssertPlainGET(t, req)
	default:
		t.Fatal("initial fetch did not request the upstream feed")
	}

	wantDue := f.clock.Now().Add(60*time.Minute + jitter)
	if state := fetchFeed(t, f, id).State; state.NextFetchAt != wantDue.UnixMilli() {
		t.Fatalf("next fetch = %v, want %v", time.UnixMilli(state.NextFetchAt), wantDue)
	}

	restarted := fetchRestartScheduler(t, f)
	f.clock.Advance(60 * time.Minute)
	fetchAssertNotDue(t, f, restarted, requests.received)
	f.clock.Advance(jitter - time.Millisecond)
	fetchAssertNotDue(t, f, restarted, requests.received)
	f.clock.Advance(time.Millisecond)
	fetchAssertSingleRequest(t, f, restarted, id, requests.received, release)
}

type fetchUpstreamRequests struct {
	url      string
	received <-chan http.Request
}

func fetchBlockingUpstream(t *testing.T) (fetchUpstreamRequests, func()) {
	t.Helper()

	received := make(chan http.Request, 4)
	first := make(chan struct{}, 1)
	first <- struct{}{}
	blocked := make(chan struct{})
	release := sync.OnceFunc(func() { close(blocked) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case received <- *r.Clone(r.Context()):
		case <-r.Context().Done():
			return
		}

		select {
		case <-first:
		case <-blocked:
		case <-r.Context().Done():
			return
		}

		w.Header().Set("ETag", `"test-feed"`)
		w.Header().Set("Last-Modified", "Tue, 01 Dec 2026 08:00:00 GMT")
		_, _ = fmt.Fprint(w, rssBody("A"))
	}))
	t.Cleanup(server.Close)
	t.Cleanup(release)

	return fetchUpstreamRequests{url: server.URL, received: received}, release
}

func fetchRestartScheduler(t *testing.T, f *fixture) *scheduler.Scheduler {
	t.Helper()

	if err := f.db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := store.Open(f.ctx, f.cfg.DataDir)
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	repo := &feed.Repo{DB: db, Clock: f.clock, NewID: f.repo.NewID, Jitter: f.repo.Jitter}

	return &scheduler.Scheduler{
		Repo: repo, Reader: f.scheduler.Reader, Settings: f.scheduler.Settings, Clock: f.clock,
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
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		message string
	}{
		{name: "network failure", message: "Get "},
		{name: "non-200", status: http.StatusServiceUnavailable, message: "upstream returned HTTP 503"},
		{name: "cannot be parsed", status: http.StatusOK, body: "invalid feed", message: "parse feed:"},
		{name: "no items", status: http.StatusOK, body: rssBody(), message: "feed has no items"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.createFeed(t)
			f.setUpstream(http.StatusOK, rssBody("processed", "pending"))
			f.fetch(t)
			f.runOne(t)
			before := fetchSnapshot(t, f, id)
			fetchAssertMixedBaseline(t, before)
			lastSuccess := fetchFeed(t, f, id).State.LastSuccessAt
			if tc.status == 0 {
				f.upstream.Close()
			} else {
				f.setUpstream(tc.status, tc.body)
			}

			f.advanceToFetch(t, id)
			f.fetch(t)
			state := fetchListState(t, f, id)
			if state.LastError == nil || !strings.Contains(*state.LastError, tc.message) {
				t.Errorf("expected feed-list error containing %q, got %+v", tc.message, state)
			}

			if !reflect.DeepEqual(state.LastSuccessAt, lastSuccess) {
				t.Error("failed fetch changed last successful fetch time")
			}

			fetchAssertSnapshot(t, before, fetchSnapshot(t, f, id))
		})
	}
}

func TestFetchReconcilesItemsAtomically(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	in := fetchFeed(t, f, id).Input
	in.Options.MaxItems = new(3)
	fetchUpdateFeed(t, f, id, in)
	f.setUpstream(http.StatusOK, rssBody("obsolete output", "obsolete job", "B"))
	f.fetch(t)
	f.runOne(t)
	f.setUpstream(http.StatusBadGateway, "")
	f.advanceToFetch(t, id)
	f.fetch(t)
	beforeState := fetchListState(t, f, id)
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
	if got := fetchListState(t, f, id); !reflect.DeepEqual(got, beforeState) {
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
	for _, tc := range []struct {
		name   string
		status item.Status
		job    bool
	}{
		{name: "no output", job: true},
		{name: "failed output", status: item.StatusFailed, job: true},
		{name: "processed output", status: item.StatusProcessed},
		{name: "filtered output", status: item.StatusFiltered},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.createFeed(t)
			f.setUpstream(http.StatusOK, fetchRSS("old", "X"))
			f.fetch(t)
			fetchSetDispatchOutput(t, f, tc.status)
			before := fetchSnapshot(t, f, id)
			fetchAssertKeys(t, before, "X")
			if before.Rows[0].Job.ID.Valid {
				t.Fatal("dispatch setup still has a job")
			}

			f.setUpstream(http.StatusOK, fetchRSS("new", "X"))
			f.advanceToFetch(t, id)
			f.fetch(t)
			fetchAssertCommitted(t, f, id)

			after := fetchSnapshot(t, f, id)
			fetchAssertKeys(t, after, "X")
			fetchAssertDispatch(t, before, after, tc.status, tc.job)
		})
	}
}

func TestFetchPreservesExistingJob(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	f.setUpstream(http.StatusOK, fetchRSS("old", "X"))
	f.fetch(t)
	before := fetchSnapshot(t, f, id)
	fetchAssertKeys(t, before, "X")
	fetchAssertJobTitle(t, before.Rows[0].Job, "old")

	f.setUpstream(http.StatusOK, fetchRSS("new", "X"))
	f.advanceToFetch(t, id)
	f.fetch(t)
	fetchAssertCommitted(t, f, id)
	fetchAssertSnapshot(t, before, fetchSnapshot(t, f, id))

	f.runOne(t)
	after := fetchSnapshot(t, f, id)
	fetchAssertKeys(t, after, "X")
	if got := after.Items[0]; got.Processing || got.Output == nil || got.Output.Status != item.StatusProcessed || got.Output.Item.Title != "old" {
		t.Fatalf("output after running original job = %+v, want processed old", got)
	}
}

func TestFetchUsesNewRetention(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	in := fetchFeed(t, f, id).Input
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

func fetchFeed(t *testing.T, f *fixture, id string) feed.Feed {
	t.Helper()

	return decodeBody[feed.Feed](t, f.request(t, http.MethodGet, "/api/feeds/"+id, nil), http.StatusOK)
}

func fetchUpdateFeed(t *testing.T, f *fixture, id string, in feed.Input) {
	t.Helper()

	decodeBody[feed.Feed](t, f.request(t, http.MethodPatch, "/api/feeds/"+id, in), http.StatusOK)
}

func fetchListState(t *testing.T, f *fixture, id string) feed.State {
	t.Helper()

	feeds := decodeBody[[]feed.Feed](t, f.request(t, http.MethodGet, "/api/feeds", nil), http.StatusOK)
	if len(feeds) != 1 || feeds[0].ID != id {
		t.Fatalf("feed list = %+v, want only %s", feeds, id)
	}

	return feeds[0].State
}

func fetchExec(t *testing.T, f *fixture, query string, args ...any) {
	t.Helper()

	if _, err := f.db.Write.ExecContext(f.ctx, query, args...); err != nil {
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

func fetchSetDispatchOutput(t *testing.T, f *fixture, status item.Status) {
	t.Helper()

	switch status {
	case "":
		fetchExec(t, f, `DELETE FROM jobs`)
	case item.StatusProcessed:
		f.runOne(t)
	default:
		claim, err := f.worker.Claim(f.ctx)
		if err != nil || claim == nil {
			t.Fatalf("claim setup job: claim=%v, error=%v", claim, err)
		}

		result := sandbox.Result{Status: status}
		if status == item.StatusFailed {
			result.Error = "test processor failure"
		}

		if committed, err := f.worker.Commit(f.ctx, claim, result); err != nil || !committed {
			t.Fatalf("commit setup output: committed=%v, error=%v", committed, err)
		}
	}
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

	items := decodeBody[[]feed.TrackedItem](t, f.request(t, http.MethodGet, "/api/feeds/"+id+"/items", nil), http.StatusOK)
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

func fetchAssertKeys(t *testing.T, saved fetchSavedItems, keys ...string) {
	t.Helper()

	if len(saved.Rows) != len(keys) || len(saved.Items) != len(keys) {
		t.Fatalf("saved items = %+v, want keys %v", saved, keys)
	}

	for position, key := range keys {
		want := "link:https://example.test/items/" + key
		if saved.Rows[position].Key != want || saved.Items[position].Position != position {
			t.Errorf("tracked item %d = key %q, position %d, want %q at %d",
				position, saved.Rows[position].Key, saved.Items[position].Position, want, position)
		}
	}
}

func fetchAssertJobTitle(t *testing.T, job fetchJob, title string) {
	t.Helper()

	var input item.Item
	if !job.ID.Valid || !job.Input.Valid {
		t.Fatalf("missing job for %q: %+v", title, job)
	}

	if err := json.Unmarshal([]byte(job.Input.String), &input); err != nil {
		t.Fatal(err)
	}

	if input.Title != title {
		t.Errorf("job title = %q, want %q", input.Title, title)
	}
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

	fetchAssertKeys(t, saved, "obsolete%20output", "obsolete%20job", "B")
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

	var jobs, outputs int
	err := f.db.Read.QueryRowContext(f.ctx, `SELECT (SELECT COUNT(*) FROM jobs), (SELECT COUNT(*) FROM output_items)`).Scan(&jobs, &outputs)
	if err != nil || jobs != 3 || outputs != 0 {
		t.Errorf("child records after pruning: jobs=%d outputs=%d error=%v, want 3 jobs and 0 outputs", jobs, outputs, err)
	}

	fetchAssertCommitted(t, f, id)
}

func fetchAssertCommitted(t *testing.T, f *fixture, id string) {
	t.Helper()

	state := fetchListState(t, f, id)
	if state.LastError != nil || state.LastSuccessAt == nil || *state.LastSuccessAt != f.clock.Now().UnixMilli() {
		t.Fatalf("fetch did not record success and clear error: %+v", state)
	}
}

func fetchAssertDispatch(t *testing.T, before, after fetchSavedItems, status item.Status, wantJob bool) {
	t.Helper()

	old, current := before.Items[0], after.Items[0]
	if status == "" && old.Output != nil {
		t.Fatalf("setup output = %+v, want none", old.Output)
	}

	if status != "" && (old.Output == nil || old.Output.Status != status) {
		t.Fatalf("setup output = %+v, want %s", old.Output, status)
	}

	if old.ID != current.ID || !reflect.DeepEqual(old.Output, current.Output) {
		t.Error("dispatch changed the tracked item's identity or output")
	}

	if current.Processing != wantJob || after.Rows[0].Job.ID.Valid != wantJob {
		t.Fatalf("dispatch job = %+v, processing = %v, want job = %v", after.Rows[0].Job, current.Processing, wantJob)
	}

	if wantJob {
		fetchAssertJobTitle(t, after.Rows[0].Job, "new")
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
