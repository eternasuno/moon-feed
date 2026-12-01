package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/httpapi"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/trial"
	"github.com/eternasuno/moon-feed/internal/worker"
)

const upstreamURL = "http://upstream.test"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}

	return fn(req)
}

type upstreamRequest struct {
	Method string
	Path   string
}

type fixture struct {
	ctx       context.Context
	clock     *clock.Fake
	db        *store.DB
	repo      *feed.Repo
	scheduler *scheduler.Scheduler
	worker    *worker.Pool
	handler   http.Handler

	cfg      config.Config
	settings *settings.Service
	newID    ids.NewID
	reader   *source.Reader
	exec     sandbox.Runner
	logger   *slog.Logger

	upstreamMu     sync.Mutex
	upstreamStatus int
	upstreamBody   string
	upstreamLog    []upstreamRequest

	session *http.Cookie
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	f := &fixture{
		ctx:   t.Context(),
		clock: clock.NewFake(time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC)),
		newID: ids.Sequence(),
		cfg: config.Config{
			Password:      "e2e-password",
			AppURL:        &url.URL{Scheme: "http", Host: "moonfeed.test"},
			SessionSecret: bytes.Repeat([]byte{1}, 32),
		},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	db, err := store.OpenMemory(f.ctx)
	if err != nil {
		t.Fatalf("open fixture database: %v", err)
	}

	f.db = db
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close fixture database: %v", err)
		}
	})
	f.settings, err = settings.Load(f.ctx, db, f.clock, f.newID, "e2e")
	if err != nil {
		t.Fatalf("load fixture settings: %v", err)
	}

	f.setUpstream(http.StatusOK, rssBody("A"))
	f.wireServices()

	return f
}

func (f *fixture) wireServices() {
	f.repo = &feed.Repo{DB: f.db, Clock: f.clock, NewID: f.newID}
	f.reader = &source.Reader{
		Client:   &http.Client{Transport: roundTripFunc(f.serveUpstream)},
		Settings: func() settings.Fetch { return f.settings.Get().Fetch },
		Clock:    f.clock,
	}
	f.worker = &worker.Pool{
		DB: f.db, Clock: f.clock, NewID: f.newID,
		Exec: f.exec, Settings: f.settings.Get, Logger: f.logger,
	}
	f.scheduler = &scheduler.Scheduler{
		Repo: f.repo, Reader: f.reader,
		Clock: f.clock, Logger: f.logger, OnDispatch: f.worker.Notify,
	}
	f.handler = httpapi.New(httpapi.Deps{
		Config: f.cfg, RSS: &rss.Renderer{DB: f.db, AppURL: f.cfg.AppURL.String()}, Feeds: f.repo, Settings: f.settings,
		Reader: f.reader, Checker: f.exec,
		Trial: &trial.Service{Repo: f.repo, Reader: f.reader, Exec: f.exec},
		Clock: f.clock, Logger: f.logger,
		OnScheduleChanged: f.scheduler.Notify, OnSettingsChanged: f.worker.Notify,
	})
}

func (f *fixture) setUpstream(status int, body string) {
	f.upstreamMu.Lock()
	defer f.upstreamMu.Unlock()

	f.upstreamStatus, f.upstreamBody = status, body
}

func (f *fixture) serveUpstream(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme == "http" && r.URL.Host == "upstream.test" {
		switch r.URL.Path {
		case "", "/", "/replacement":
			return f.upstreamResponse(r), nil
		}
	}

	return nil, fmt.Errorf("unexpected upstream URL %s", r.URL)
}

func (f *fixture) upstreamResponse(r *http.Request) *http.Response {
	path := r.URL.Path
	if path == "" {
		path = "/"
	}

	f.upstreamMu.Lock()
	f.upstreamLog = append(f.upstreamLog, upstreamRequest{Method: r.Method, Path: path})
	status, body := f.upstreamStatus, f.upstreamBody
	f.upstreamMu.Unlock()

	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)

	return w.Result()
}

func (f *fixture) requests() []upstreamRequest {
	f.upstreamMu.Lock()
	defer f.upstreamMu.Unlock()

	return slices.Clone(f.upstreamLog)
}

func (f *fixture) request(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode %s %s request: %v", method, path, err)
		}

		payload = bytes.NewReader(encoded)
	}

	r := httptest.NewRequestWithContext(t.Context(), method, path, payload)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(f.sessionCookie(t))
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)

	return w
}

func (f *fixture) sessionCookie(t *testing.T) *http.Cookie {
	t.Helper()

	if f.session != nil && f.clock.Now().Before(f.session.Expires) {
		return f.session
	}

	payload, err := json.Marshal(map[string]string{"password": f.cfg.Password})
	if err != nil {
		t.Fatalf("encode fixture login: %v", err)
	}

	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/login", bytes.NewReader(payload))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("fixture login returned status %d: %s", w.Code, w.Body.String())
	}

	res := w.Result()
	defer res.Body.Close()
	cookies := res.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("fixture login set %d cookies, want 1", len(cookies))
	}

	f.session = cookies[0]

	return f.session
}

func decodeBody[T any](t *testing.T, w *httptest.ResponseRecorder, status int) T {
	t.Helper()

	if w.Code != status {
		t.Fatalf("response status = %d, want %d: %s", w.Code, status, w.Body.String())
	}

	var result T
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v; body: %s", err, w.Body.String())
	}

	return result
}

func (f *fixture) createFeed(t *testing.T) string {
	t.Helper()

	input := feed.Input{
		Name:   "Test feed",
		Source: source.Source{Kind: source.KindRSSURL, Value: upstreamURL},
		Channel: source.Channel{
			Title: "Test feed", Description: "Test output", Link: "https://example.test/", Language: "en",
		},
	}
	w := f.request(t, http.MethodPost, "/api/feeds", input)
	created := decodeBody[feed.Feed](t, w, http.StatusCreated)
	if created.ID == "" {
		t.Fatalf("create feed returned an empty id: %s", w.Body.String())
	}

	return created.ID
}

func (f *fixture) fetch(t *testing.T) {
	t.Helper()

	if err := f.scheduler.FetchDue(f.ctx); err != nil {
		t.Fatalf("fetch due feeds: %v", err)
	}
}

func (f *fixture) runOne(t *testing.T) {
	t.Helper()

	if _, err := f.worker.RunOne(f.ctx); err != nil {
		t.Fatalf("run one job: %v", err)
	}
}

func (f *fixture) advanceToFetch(t *testing.T, feedID string) {
	t.Helper()

	current, err := f.repo.Get(f.ctx, feedID)
	if err != nil {
		t.Fatalf("get feed %s: %v", feedID, err)
	}

	due := time.UnixMilli(current.State.NextFetchAt)
	if wait := due.Sub(f.clock.Now()); wait > 0 {
		f.clock.Advance(wait)
	}
}

func refetch(t *testing.T, f *fixture, id, body string) {
	t.Helper()

	f.setUpstream(http.StatusOK, body)
	f.advanceToFetch(t, id)
	f.fetch(t)
}

func rssBody(titles ...string) string {
	type rssItem struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
	}

	doc := struct {
		XMLName     xml.Name  `xml:"rss"`
		Version     string    `xml:"version,attr"`
		Title       string    `xml:"channel>title"`
		Description string    `xml:"channel>description"`
		Link        string    `xml:"channel>link"`
		Language    string    `xml:"channel>language"`
		Items       []rssItem `xml:"channel>item"`
	}{
		Version: "2.0", Title: "Upstream", Description: "Upstream feed",
		Link: "https://example.test/", Language: "en",
		Items: make([]rssItem, 0, len(titles)),
	}
	for _, title := range titles {
		doc.Items = append(doc.Items, rssItem{Title: title, Link: "https://example.test/items/" + url.PathEscape(title)})
	}

	body, err := xml.Marshal(doc)
	if err != nil {
		panic(err)
	}

	return xml.Header + string(body)
}
