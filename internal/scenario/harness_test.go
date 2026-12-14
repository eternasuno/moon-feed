package scenario

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eternasuno/moon-feed/internal/apitoken"
	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/httpapi"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/llm"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/upstream"
	"github.com/eternasuno/moon-feed/internal/worker"
	"github.com/eternasuno/moon-feed/internal/worker/workertest"
	"github.com/mmcdole/gofeed"
)

const (
	origin        = "https://moonfeed.test"
	indexHTML     = "<!doctype html><title>Moonfeed</title>"
	scriptsPath   = "/api/scripts"
	feedsPath     = "/api/feeds"
	tokensPath    = "/api/tokens"
	adminPassword = "scenario-admin-password"
	pollInterval  = 5 * time.Minute
)

type pollClock struct {
	*clock.Fake
	ready chan struct{}
}

func (c pollClock) After(d time.Duration) <-chan time.Time {
	timer := c.Fake.After(d)
	if d == pollInterval {
		c.ready <- struct{}{}
	}

	return timer
}

type fixture struct {
	db        *store.DB
	clock     pollClock
	transport *fixtureTransport
	cache     *cache.Store
	prefs     *settings.Service
	scheduler *scheduler.Scheduler
	api       http.Handler
	session   *http.Cookie
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	c := pollClock{Fake: clock.NewFake(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)), ready: make(chan struct{}, 1)}
	newID := ids.Sequence()
	prefs, err := settings.Load(t.Context(), db, newID, "scenario")
	if err != nil {
		t.Fatal(err)
	}

	transport := &fixtureTransport{
		responses: make(map[string]upstreamResponse), requestCounts: make(map[string]int),
	}
	client := netguard.NewClient(false)
	client.Transport = transport
	fetcher := &upstream.Fetcher{Client: client, UserAgent: func() string { return prefs.Get().UserAgent }}
	service := &catalog.Service{DB: db, Clock: c.Fake, NewID: newID, Settings: prefs, Compiler: sandbox.Check, Checker: fetcher}
	caches := &cache.Store{DB: db, NewID: newID, Clock: c.Fake}
	usage := &llm.Usage{DB: db, Clock: c.Fake, NewID: newID, Settings: prefs}
	logger := slog.New(slog.DiscardHandler)
	gate := runner.NewGate(prefs.Get().Concurrency)
	engine := &worker.Client{Spawner: workertest.PipeSpawner{Deps: worker.ServeDeps{
		Clock:    c.Fake,
		Fetchers: worker.HTTPFetchers(func(bool) *http.Client { return client }, client),
	}}}
	runs := &runner.Runner{
		DB: db, Clock: c.Fake, NewID: newID, Settings: prefs, Engine: engine,
		Cache: caches, LLM: &llm.Client{HTTP: client, Settings: prefs}, LLMCalls: usage, Gate: gate, RSSURL: origin,
	}
	schedule := &scheduler.Scheduler{DB: db, Clock: c, Runner: runs, LLMCalls: usage}
	tokens := &apitoken.Service{DB: db, Clock: c.Fake, NewID: newID, Rand: tokenEntropy()}

	deps := httpapi.Deps{
		Config: config.Config{
			AppURL:        &url.URL{Scheme: "https", Host: "moonfeed.test"},
			Password:      adminPassword,
			SessionSecret: []byte("fixture session secret"),
		},
		Clock: c.Fake, Feeds: service, Scripts: service, Settings: prefs, Trial: runs, Outputs: db.Read, Logger: logger,
		Tokens: tokens,
		Cache:  caches,
		Static: fstest.MapFS{"index.html": {Data: []byte(indexHTML)}},
	}
	f := &fixture{
		db: db, clock: c, transport: transport, cache: caches, prefs: prefs, scheduler: schedule,
		api: httpapi.New(deps),
	}
	login := f.request(t, http.MethodPost, "/api/login", map[string]string{"password": adminPassword}, http.StatusNoContent)
	cookies := (&http.Response{Header: login.Header()}).Cookies()
	if len(cookies) != 1 {
		t.Fatalf("login returned %d cookies", len(cookies))
	}

	f.session = cookies[0]

	return f
}

func tokenEntropy() *bytes.Reader {
	const tokenBytes = 32
	entropy := make([]byte, tokenBytes*apitoken.MaxTokens)
	for i := range apitoken.MaxTokens {
		entropy[tokenBytes*i] = byte(i)
	}

	return bytes.NewReader(entropy)
}

func (f *fixture) createToken(t *testing.T, name string, expiresAt *int64) apitoken.Created {
	t.Helper()
	input := apitoken.CreateInput{Name: name, ExpiresAt: expiresAt}
	rec := f.request(t, http.MethodPost, tokensPath, input, http.StatusCreated)
	created := decode[apitoken.Created](t, rec)
	if created.ID == "" || created.Secret == "" {
		t.Fatal("token creation did not return an ID and plaintext token")
	}

	return created
}

func (f *fixture) request(t *testing.T, method, path string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := f.sessionRequest(t, method, path, body)

	return serve(t, f.api, req, status)
}

func (f *fixture) sessionRequest(t *testing.T, method, path string, body any) *http.Request {
	t.Helper()
	req := newRequest(t, method, path, body)
	req.Header.Set("Origin", origin)
	if f.session != nil {
		req.AddCookie(f.session)
	}

	return req
}

func (f *fixture) bearerRequest(t *testing.T, method, path, token string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := newRequest(t, method, path, body)
	req.Header.Set("Authorization", "Bearer "+token)

	return serve(t, f.api, req, status)
}

func newRequest(t *testing.T, method, path string, body any) *http.Request {
	t.Helper()
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}

	req := httptest.NewRequestWithContext(t.Context(), method, origin+path, bytes.NewReader(encoded))
	req.Header.Set("Content-Type", "application/json")

	return req
}

func serve(t *testing.T, handler http.Handler, req *http.Request, status int) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Fatalf("%s %s returned %d, want %d: %s", req.Method, req.URL.Path, rec.Code, status, rec.Body)
	}

	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}

	return result
}

func (f *fixture) createScript(t *testing.T, name, code string, feedIDs ...string) string {
	t.Helper()
	input := catalog.ScriptInput{Name: name, Code: code, FeedIDs: feedIDs}
	rec := f.request(t, http.MethodPost, scriptsPath, input, http.StatusCreated)

	return decode[catalog.ScriptDetail](t, rec).ID
}

func (f *fixture) script(t *testing.T, id string) catalog.ScriptDetail {
	t.Helper()

	return decode[catalog.ScriptDetail](t, f.request(t, http.MethodGet, scriptsPath+"/"+id, nil, http.StatusOK))
}

func (f *fixture) patchScript(t *testing.T, id string, patch catalog.ScriptPatch) {
	t.Helper()
	f.request(t, http.MethodPatch, scriptsPath+"/"+id, patch, http.StatusOK)
}

func (f *fixture) createFeed(t *testing.T, name, address string, maxItems *int) catalog.Feed {
	t.Helper()
	input := catalog.FeedInput{Name: name, URL: address, MaxItems: maxItems}

	return decode[catalog.Feed](t, f.request(t, http.MethodPost, feedsPath, input, http.StatusCreated))
}

func (f *fixture) outputURL(t *testing.T, id string) string {
	t.Helper()
	detail := decode[struct {
		OutputURL string `json:"output_url"`
	}](t, f.request(t, http.MethodGet, scriptsPath+"/"+id, nil, http.StatusOK))

	return detail.OutputURL
}

func (f *fixture) output(t *testing.T, id string, status int) *httptest.ResponseRecorder {
	t.Helper()

	return serve(t, f.api, outputRequest(t, id), status)
}

func outputRequest(t *testing.T, id string) *http.Request {
	t.Helper()

	return httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+"/rss/"+id+".xml", nil)
}

func parseRSS(t *testing.T, xml string) *gofeed.Feed {
	t.Helper()
	feed, err := gofeed.NewParser().ParseString(xml)
	if err != nil {
		t.Fatalf("reader cannot parse RSS: %v\n%s", err, xml)
	}

	return feed
}

func (f *fixture) published(t *testing.T, id, title string) *gofeed.Feed {
	t.Helper()
	feed := parseRSS(t, f.output(t, id, http.StatusOK).Body.String())
	if feed.Title != title {
		t.Fatalf("published title = %q, want %q", feed.Title, title)
	}

	return feed
}

type schedulerRun struct {
	done chan struct{}
	err  error
	stop func()
}

func (f *fixture) launchScheduler(ctx context.Context) *schedulerRun {
	ctx, cancel := context.WithCancel(ctx)
	run := &schedulerRun{done: make(chan struct{})}
	run.stop = func() {
		cancel()
		<-run.done
	}
	go func() {
		defer close(run.done)
		run.err = f.scheduler.Run(ctx)
	}()

	return run
}

func (f *fixture) startScheduler(t *testing.T) *schedulerRun {
	t.Helper()
	run := f.launchScheduler(t.Context())
	stop := run.stop
	run.stop = sync.OnceFunc(func() {
		stop()
		if run.err != nil {
			t.Errorf("scheduler: %v", run.err)
		}
	})
	t.Cleanup(run.stop)

	return run
}

func (run *schedulerRun) wait(t *testing.T, ready <-chan struct{}) {
	t.Helper()
	select {
	case <-ready:
	case <-run.done:
		run.stop()
		if run.err == nil {
			t.Error("scheduler exited before readiness")
		}

		t.FailNow()
	}
}

func (f *fixture) startBlockedFeedRun(t *testing.T) (string, *fetchBarrier, *schedulerRun) {
	t.Helper()
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	id := f.createScript(t, "P", feedTitle, feed.ID)
	blocked := f.transport.block(rssURL, oneRSS)

	return id, blocked, f.startSchedulerWithBlockedFetch(t, blocked)
}

func (f *fixture) startSchedulerWithBlockedFetch(t *testing.T, fetch *fetchBarrier) *schedulerRun {
	t.Helper()
	run := f.startScheduler(t)
	run.wait(t, fetch.entered)
	run.wait(t, f.clock.ready)

	return run
}

// Once a poll registers its timer no more claims can start until the clock ticks.
// Holding every slot then confirms all workers from that poll have finalized.
func (f *fixture) drainRuns(t *testing.T) {
	t.Helper()
	gate := f.scheduler.Runner.Gate
	for range f.prefs.Get().Concurrency {
		if err := gate.Acquire(t.Context()); err != nil {
			t.Fatal(err)
		}

		defer gate.Release()
	}
}

func (f *fixture) runDue(t *testing.T) {
	t.Helper()
	run := f.startScheduler(t)
	run.wait(t, f.clock.ready)
	f.drainRuns(t)
	run.stop()
}

func (f *fixture) assertDueAt(t *testing.T, id string, at time.Time) {
	t.Helper()
	next := f.script(t, id).NextRunAt
	if next == nil {
		t.Fatalf("no next run, want %s", at)
	}

	if got := time.UnixMilli(*next); !got.Equal(at) {
		t.Fatalf("next run = %s, want %s", got, at)
	}
}

func (f *fixture) nextVersion(t *testing.T, id, code string) {
	t.Helper()
	f.patchScript(t, id, catalog.ScriptPatch{Code: &code})
	next := f.script(t, id).NextRunAt
	if next == nil {
		t.Fatal("script has no next run scheduled")
	}

	f.clock.Advance(time.UnixMilli(*next).Sub(f.clock.Now()))
	f.runDue(t)
}

func (f *fixture) assertFailure(t *testing.T, id string, fragments ...string) *catalog.RunSummary {
	t.Helper()
	lastRun := f.script(t, id).LastRun
	if lastRun == nil || lastRun.Status != "failed" {
		t.Fatalf("last run = %+v, want failed", lastRun)
	}

	assertContains(t, lastRun.Error, fragments...)

	return lastRun
}
