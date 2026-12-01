// Package httpapi serves the admin REST API, the output RSS and the SPA.
package httpapi

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/trial"
)

// ScriptChecker validates a process script before saving; sandbox.Runner
// implements it.
type ScriptChecker interface {
	Check(code string) error
}

// TrialRunner runs drafts; *trial.Service implements it.
type TrialRunner interface {
	Samples(ctx context.Context, feedID string) ([]item.Item, error)
	Run(ctx context.Context, feedID, code string, it item.Item) (trial.Outcome, error)
}

// Deps are the services the API uses.
type Deps struct {
	Config   config.Config
	DB       *store.DB
	Feeds    *feed.Repo
	Settings *settings.Service
	Reader   scheduler.SourceReader
	Checker  ScriptChecker
	Trial    TrialRunner
	Clock    clock.Clock
	Static   fs.FS // root of the built SPA (contains index.html)
	Logger   *slog.Logger
	// OnScheduleChanged wakes the scheduler after a feed is created or its
	// source or interval changes, or settings change.
	OnScheduleChanged func()
	// OnSettingsChanged applies new settings (e.g. worker concurrency).
	OnSettingsChanged func()
}

// Server holds the dependencies of the handlers.
type Server struct {
	Deps
	limiter *loginLimiter
}

// New returns the HTTP handler.
func New(d Deps) http.Handler {
	s := &Server{Deps: d, limiter: newLoginLimiter(d.Clock)}

	return s.securityHeaders(s.routes())
}

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/session", s.handleSession)

	api := func(pattern string, h http.HandlerFunc) {
		mux.Handle(pattern, s.requireSession(s.checkCSRF(h)))
	}
	api("POST /api/upstream-info", s.handleUpstreamInfo)
	api("GET /api/feeds", s.handleListFeeds)
	api("POST /api/feeds", s.handleCreateFeed)
	api("GET /api/feeds/{id}", s.handleGetFeed)
	api("PATCH /api/feeds/{id}", s.handleUpdateFeed)
	api("DELETE /api/feeds/{id}", s.handleDeleteFeed)
	api("GET /api/feeds/{id}/items", s.handleFeedItems)
	api("GET /api/feeds/{id}/processor", s.handleGetProcessor)
	api("PUT /api/feeds/{id}/processor", s.handleSaveProcessor)
	api("POST /api/feeds/{id}/trial/samples", s.handleTrialSamples)
	api("POST /api/feeds/{id}/trial/run", s.handleTrialRun)
	api("GET /api/settings", s.handleGetSettings)
	api("PUT /api/settings", s.handleSaveSettings)
	api("GET /api/script-docs", s.handleScriptDocs)
	mux.Handle("/api", s.requireSession(http.HandlerFunc(s.handleAPINotFound)))
	mux.Handle("/api/", s.requireSession(http.HandlerFunc(s.handleAPINotFound)))

	mux.HandleFunc("GET /feeds/{file}", s.handleRSS)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	spa := http.NewServeMux()
	spa.Handle("GET /", s.staticHandler())
	mux.Handle("/", spa)

	return mux
}
