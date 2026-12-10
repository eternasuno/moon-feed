// Package httpapi serves the admin REST API and the SPA on one listener and the output RSS on another.
package httpapi

import (
	"context"
	"database/sql"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/settings"
)

const requestTimeout = 30 * time.Second

type feeds interface {
	ListFeeds(context.Context) ([]catalog.Feed, error)
	GetFeed(context.Context, string) (catalog.Feed, error)
	CreateFeed(context.Context, catalog.FeedInput) (catalog.Feed, error)
	UpdateFeed(context.Context, string, catalog.FeedPatch) (catalog.Feed, error)
	DeleteFeed(context.Context, string) error
}

type scripts interface {
	ListScripts(context.Context) ([]catalog.ScriptSummary, error)
	GetScript(context.Context, string) (catalog.ScriptDetail, error)
	CreateScript(context.Context, catalog.ScriptInput) (catalog.ScriptDetail, error)
	UpdateScript(context.Context, string, catalog.ScriptPatch) (catalog.ScriptDetail, error)
	DeleteScript(context.Context, string) error
	Stats(context.Context) (catalog.Stats, error)
	ListRuns(context.Context, string) ([]catalog.RunSummary, error)
	GetRun(context.Context, string, string) (catalog.RunDetail, error)
}

type trialRunner interface {
	Trial(context.Context, runner.TrialRequest) (runner.TrialResult, error)
}

type preferences interface {
	Get() settings.Settings
	Save(context.Context, settings.Settings) error
}

type outputReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Deps are the services the API uses.
type Deps struct {
	Config   config.Config
	Feeds    feeds
	Scripts  scripts
	Settings preferences
	Trial    trialRunner
	Outputs  outputReader
	Clock    clock.Clock
	Static   fs.FS // Root of the built SPA (contains index.html).
	Logger   *slog.Logger
}

// server holds the dependencies of the handlers.
type server struct {
	Deps
	limiter *loginLimiter
}

// NewAdmin returns the handler for the admin API and the SPA.
func NewAdmin(d Deps) http.Handler {
	s := newServer(d)
	s.limiter = newLoginLimiter(d.Clock)

	return securityHeaders(s.adminRoutes())
}

// NewRSS returns the handler for the output feeds.
func NewRSS(d Deps) http.Handler {
	return securityHeaders(newServer(d).rssRoutes())
}

func newServer(d Deps) *server {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}

	return &server{Deps: d}
}

func (s *server) rssRoutes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /rss/{file}", withTimeout(http.HandlerFunc(s.handleRSS)))
	mux.Handle("GET /healthz", withTimeout(http.HandlerFunc(handleHealth)))

	return mux
}

func (s *server) adminRoutes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("POST /api/login", withTimeout(s.checkCSRF(http.HandlerFunc(s.handleLogin))))

	api := func(pattern string, h http.HandlerFunc) {
		mux.Handle(pattern, withTimeout(s.requireSession(s.checkCSRF(h))))
	}
	api("POST /api/logout", s.handleLogout)
	api("GET /api/session", s.handleSession)
	api("GET /api/feeds", s.handleListFeeds)
	api("GET /api/feeds/{id}", s.handleGetFeed)
	api("DELETE /api/feeds/{id}", s.handleDeleteFeed)
	mux.Handle("POST /api/feeds", s.feedWrite(s.handleCreateFeed))
	mux.Handle("PATCH /api/feeds/{id}", s.feedWrite(s.handleUpdateFeed))
	api("GET /api/stats", s.handleStats)
	api("GET /api/scripts", s.handleListScripts)
	api("POST /api/scripts", s.handleCreateScript)
	api("GET /api/scripts/{id}", s.handleGetScript)
	api("PATCH /api/scripts/{id}", s.handleUpdateScript)
	api("DELETE /api/scripts/{id}", s.handleDeleteScript)
	api("GET /api/scripts/{id}/runs", s.handleListRuns)
	api("GET /api/scripts/{id}/runs/{run_id}", s.handleGetRun)
	mux.Handle("POST /api/trial", s.requireSession(s.checkCSRF(http.HandlerFunc(s.handleTrial))))
	api("GET /api/settings", s.handleGetSettings)
	api("PUT /api/settings", s.handleSaveSettings)
	api("GET /api/script-docs", handleScriptDocs)
	api("/api", s.handleAPINotFound)
	api("/api/", s.handleAPINotFound)

	mux.Handle("/rss/", http.NotFoundHandler())
	mux.Handle("GET /healthz", withTimeout(http.HandlerFunc(handleHealth)))
	spa := http.NewServeMux()
	spa.Handle("GET /", withTimeout(http.HandlerFunc(s.handleStatic)))
	mux.Handle("/", spa)

	return mux
}

func (s *server) feedWrite(h http.HandlerFunc) http.Handler {
	return s.requireSession(s.checkCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), settings.FetchTimeout)
		defer cancel()

		// Allow the handler to send the upstream error after the fetch deadline.
		deadline, _ := ctx.Deadline()
		_ = http.NewResponseController(w).SetWriteDeadline(deadline.Add(requestTimeout))
		h.ServeHTTP(w, r.WithContext(ctx))
	})))
}

func withTimeout(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()

		// The server has no global write timeout so trial runs can use their own deadline.
		deadline, _ := ctx.Deadline()
		_ = http.NewResponseController(w).SetWriteDeadline(deadline)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}
