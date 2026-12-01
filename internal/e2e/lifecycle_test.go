package e2e

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/worker"
)

func TestLifecycleRejectsSyntaxError(t *testing.T) {
	lifecycleRequireRejected(t, "\nlocal = 1", "script:2:")
}

func TestLifecycleRejectsMissingProcess(t *testing.T) {
	lifecycleRequireRejected(t, "local function transform(item) return item end", "process is missing")
}

func TestLifecycleClearScript(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	body := strings.Replace(rssBody("Original"), "</item>", `<description>Upstream description</description><category>News</category></item>`, 1)
	f.setUpstream(http.StatusOK, body)
	lifecycleSaveScript(t, f, id, `function process(item) return {title = "Modified"} end`)
	f.fetch(t)
	pending := lifecycleItems(t, f, id)
	if len(pending) != 1 || !pending[0].Processing || pending[0].Output != nil {
		t.Fatalf("items before clear = %+v, want one pending job", pending)
	}

	lifecycleSaveScript(t, f, id, "")
	lifecycleRequireScript(t, f, id, "")
	f.runOne(t)
	completed := lifecycleRequireProcessed(t, f, id, "Original")[0]
	want := item.Item{
		Title: "Original", Link: "https://example.test/items/Original",
		Description: "Upstream description", Categories: []string{"News"},
	}
	if completed.ID != pending[0].ID || !reflect.DeepEqual(completed.Output.Item, want) {
		t.Fatalf("completed item = %+v, want tracked item %s with upstream data %+v", completed.Output.Item, pending[0].ID, want)
	}
}

func TestLifecycleConcurrency(t *testing.T) {
	f := newFixture(t)
	const code = `function process(item) item.title = "Processed " .. item.title; return item end`
	firstFeed := f.createFeed(t)
	lifecycleSaveScript(t, f, firstFeed, code)
	f.setUpstream(http.StatusOK, rssBody("A", "B"))
	f.fetch(t)
	secondFeed := f.createFeed(t)
	lifecycleSaveScript(t, f, secondFeed, code)
	f.setUpstream(http.StatusOK, rssBody("C"))
	f.fetch(t)
	lifecycleRequireJobCounts(t, f, 0, 3)

	synctest.Test(t, func(t *testing.T) {
		started, stop := lifecycleStartPool(t, f.worker)
		defer stop()

		first := lifecycleStarted(t, started)
		second := lifecycleStarted(t, started)
		titles := []string{first.title, second.title}
		slices.Sort(titles)
		if !slices.Equal(titles, []string{"A", "B"}) {
			t.Fatalf("first two starts = %v, want A and B", titles)
		}

		lifecycleRequireWaiting(t, started)
		lifecycleRequireJobCounts(t, f, 2, 1)
		close(first.release)
		third := lifecycleStarted(t, started)
		if third.title != "C" {
			t.Fatalf("third start = %q, want C", third.title)
		}

		close(second.release)
		close(third.release)
		synctest.Wait()
		lifecycleRequireProcessed(t, f, firstFeed, "Processed A", "Processed B")
		lifecycleRequireProcessed(t, f, secondFeed, "Processed C")
	})
}

func TestLifecycleRestart(t *testing.T) {
	f := newFixture(t)
	id := f.createFeed(t)
	previous := lifecycleQueueRestartJobs(t, f, id)

	synctest.Test(t, func(t *testing.T) {
		started, stop := lifecycleStartPool(t, f.worker)
		defer stop()

		lifecycleFirstRestartRuns(t, started)
		lifecycleRequireWaiting(t, started)
		lifecycleRequirePreviousRSS(t, f, id, previous)
	})

	lifecycleReopen(t, f)
	lifecycleRequireJobCounts(t, f, 2, 1)
	if err := f.worker.Recover(f.ctx); err != nil {
		t.Fatalf("recover pending jobs: %v", err)
	}

	lifecycleRequirePreviousRSS(t, f, id, previous)
	synctest.Test(t, func(t *testing.T) {
		started, stop := lifecycleStartPool(t, f.worker)
		defer stop()

		runs := lifecycleFirstRestartRuns(t, started)
		lifecycleRequireWaiting(t, started)
		lifecycleRequirePreviousRSS(t, f, id, previous)
		close(runs["E retry"])
		third := lifecycleStarted(t, started)
		if third.title != "C" {
			t.Fatalf("third recovery start = %q, want C", third.title)
		}

		lifecycleRequireReplacementRSS(t, f, id, previous)
		close(runs["B"])
		close(third.release)
		synctest.Wait()
		lifecycleRequireProcessed(t, f, id, "Processed E retry", "Processed B", "Processed C")
	})
}

func lifecycleRequireRejected(t *testing.T, draft, message string) {
	t.Helper()

	f := newFixture(t)
	id := f.createFeed(t)
	const original = `function process(item) return item end`
	lifecycleSaveScript(t, f, id, original)
	res := f.request(t, http.MethodPut, "/api/feeds/"+id+"/processor", map[string]string{"code": draft})
	failure := decodeBody[struct {
		Error struct{ Code, Field, Message string }
	}](t, res, http.StatusUnprocessableEntity)
	if failure.Error.Code != apperr.CodeScript || failure.Error.Field != "code" || !strings.Contains(failure.Error.Message, message) {
		t.Fatalf("save error = %+v, want a script error on code containing %q", failure.Error, message)
	}

	lifecycleRequireScript(t, f, id, original)
}

func lifecycleSaveScript(t *testing.T, f *fixture, id, code string) {
	t.Helper()

	res := f.request(t, http.MethodPut, "/api/feeds/"+id+"/processor", map[string]string{"code": code})
	saved := decodeBody[map[string]string](t, res, http.StatusOK)
	if got, ok := saved["code"]; !ok || got != code {
		t.Fatalf("save response = %v, want code %q", saved, code)
	}
}

func lifecycleRequireScript(t *testing.T, f *fixture, id, code string) {
	t.Helper()

	res := f.request(t, http.MethodGet, "/api/feeds/"+id+"/processor", nil)
	saved := decodeBody[map[string]string](t, res, http.StatusOK)
	if got, ok := saved["code"]; !ok || got != code {
		t.Fatalf("read response = %v, want code %q", saved, code)
	}
}

func lifecycleItems(t *testing.T, f *fixture, id string) []feed.TrackedItem {
	t.Helper()

	res := f.request(t, http.MethodGet, "/api/feeds/"+id+"/items", nil)

	return decodeBody[[]feed.TrackedItem](t, res, http.StatusOK)
}

func lifecycleRequireProcessed(t *testing.T, f *fixture, id string, titles ...string) []feed.TrackedItem {
	t.Helper()

	tracked := lifecycleItems(t, f, id)
	if len(tracked) != len(titles) {
		t.Fatalf("feed %s has %d items, want %d", id, len(tracked), len(titles))
	}

	for i, entry := range tracked {
		if entry.Processing || entry.Output == nil {
			t.Fatalf("tracked item %s = %+v, want completed output", entry.ID, entry)
		}

		if out := entry.Output; out.Status != item.StatusProcessed || out.Error != nil || out.Item.Title != titles[i] {
			t.Fatalf("output %d = %+v, want processed %q without an error", i, out, titles[i])
		}
	}

	return tracked
}

func lifecycleRequireJobCounts(t *testing.T, f *fixture, claimed, queued int) {
	t.Helper()

	var gotClaimed, gotQueued int
	err := f.db.Read.QueryRowContext(f.ctx, `
		SELECT COUNT(claimed_at), COUNT(*) - COUNT(claimed_at) FROM jobs`).Scan(&gotClaimed, &gotQueued)
	if err != nil {
		t.Fatalf("read job counts: %v", err)
	}

	if gotClaimed != claimed || gotQueued != queued {
		t.Fatalf("job counts = %d claimed, %d queued, want %d claimed, %d queued", gotClaimed, gotQueued, claimed, queued)
	}
}

type lifecycleRun struct {
	title   string
	release chan struct{}
}

type lifecycleBlockingExecutor struct {
	delegate worker.Executor
	started  chan<- lifecycleRun
}

func (e lifecycleBlockingExecutor) Run(ctx context.Context, req sandbox.Request) sandbox.Result {
	run := lifecycleRun{title: req.Item.Title, release: make(chan struct{})}
	e.started <- run
	select {
	case <-run.release:
	case <-ctx.Done():
	}

	return e.delegate.Run(ctx, req)
}

func lifecycleStartPool(t *testing.T, pool *worker.Pool) (<-chan lifecycleRun, func()) {
	t.Helper()

	started := make(chan lifecycleRun, 3)
	pool.Exec = lifecycleBlockingExecutor{delegate: pool.Exec, started: started}
	ctx, cancel := context.WithCancel(t.Context())
	pool.Start(ctx)

	return started, func() {
		cancel()
		pool.Wait()
	}
}

func lifecycleStarted(t *testing.T, started <-chan lifecycleRun) lifecycleRun {
	t.Helper()

	synctest.Wait()
	select {
	case run := <-started:
		return run
	default:
		t.Fatal("expected a job to start")
	}

	return lifecycleRun{}
}

func lifecycleRequireWaiting(t *testing.T, started <-chan lifecycleRun) {
	t.Helper()

	synctest.Wait()
	select {
	case run := <-started:
		t.Fatalf("job %q started while both worker slots were occupied", run.title)
	default:
	}
}

func lifecycleFirstRestartRuns(t *testing.T, started <-chan lifecycleRun) map[string]chan struct{} {
	t.Helper()

	first := lifecycleStarted(t, started)
	second := lifecycleStarted(t, started)
	runs := map[string]chan struct{}{first.title: first.release, second.title: second.release}
	if runs["E retry"] == nil || runs["B"] == nil {
		t.Fatalf("running jobs = %q and %q, want E retry and B", first.title, second.title)
	}

	return runs
}

func lifecycleQueueRestartJobs(t *testing.T, f *fixture, id string) lifecycleRSSItem {
	t.Helper()

	f.setUpstream(http.StatusOK, rssBody("E"))
	lifecycleSaveScript(t, f, id, `function process(item) error("initial failure") end`)
	f.fetch(t)
	f.runOne(t)
	previous := lifecycleRSS(t, f, id)
	if len(previous) != 1 || previous[0].GUID == "" || previous[0].Title != "E" || !strings.Contains(previous[0].Description, "initial failure") {
		t.Fatalf("RSS after failure = %+v, want E with its error and a GUID", previous)
	}

	lifecycleSaveScript(t, f, id, `function process(item) item.title = "Processed " .. item.title; return item end`)
	body := strings.Replace(rssBody("E", "B", "C"), "<title>E</title>", "<title>E retry</title>", 1)
	f.setUpstream(http.StatusOK, body)
	f.advanceToFetch(t, id)
	f.fetch(t)

	return previous[0]
}

func lifecycleReopen(t *testing.T, f *fixture) {
	t.Helper()

	if err := f.db.Close(); err != nil {
		t.Fatalf("close database before restart: %v", err)
	}

	db, err := store.Open(f.ctx, f.cfg.DataDir)
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close reopened database: %v", err)
		}
	})
	f.db = db
	f.settings, err = settings.Load(f.ctx, db, f.clock, f.newID, "e2e")
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}

	f.wireServices()
	t.Cleanup(f.reader.Client.CloseIdleConnections)
}

type lifecycleRSSItem struct {
	GUID        string `xml:"guid"`
	Title       string `xml:"title"`
	Description string `xml:"description"`
}

func lifecycleRSS(t *testing.T, f *fixture, id string) []lifecycleRSSItem {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/feeds/"+id+".xml", nil)
	res := httptest.NewRecorder()
	f.handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("public RSS response = %d: %s", res.Code, res.Body.String())
	}

	var doc struct {
		Items []lifecycleRSSItem `xml:"channel>item"`
	}
	if err := xml.Unmarshal(res.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode public RSS: %v", err)
	}

	return doc.Items
}

func lifecycleRequirePreviousRSS(t *testing.T, f *fixture, id string, previous lifecycleRSSItem) {
	t.Helper()

	if got := lifecycleRSS(t, f, id); !slices.Equal(got, []lifecycleRSSItem{previous}) {
		t.Fatalf("public RSS while retry is pending = %+v, want previous failed item %+v", got, previous)
	}
}

func lifecycleRequireReplacementRSS(t *testing.T, f *fixture, id string, previous lifecycleRSSItem) {
	t.Helper()

	got := lifecycleRSS(t, f, id)
	if len(got) != 1 || got[0].GUID == "" || got[0].GUID == previous.GUID || got[0].Title != "Processed E retry" || strings.Contains(got[0].Description, "initial failure") {
		t.Fatalf("public RSS after commit = %+v, want the successful replacement for %+v", got, previous)
	}
}
