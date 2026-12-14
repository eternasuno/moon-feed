// Package httpapi serves output feeds, the internal and external APIs, and the SPA.
package httpapi

import (
	"context"
	"database/sql"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/eternasuno/moon-feed/internal/cache"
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
	RunNow(context.Context, string) error
	Stats(context.Context) (catalog.Stats, error)
	ListRuns(context.Context, string) ([]catalog.RunSummary, error)
	GetRun(context.Context, string, string) (catalog.RunDetail, error)
}

type cacheEntries interface {
	List(context.Context, string, cache.ListQuery) (cache.Page, error)
	Get(context.Context, string, string) (cache.EntryValue, error)
	DeleteEntries(context.Context, string, []string) (int64, error)
}

type trialRunner interface {
	Trial(context.Context, runner.TrialRequest) (runner.TrialResult, error)
}

type preferences interface {
	Get() settings.Settings
	Update(context.Context, func(settings.Settings) settings.Settings) (settings.Settings, error)
}

type outputReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Deps are the services the API uses.
type Deps struct {
	Config   config.Config
	Feeds    feeds
	Scripts  scripts
	Cache    cacheEntries
	Tokens   tokens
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

// New returns the handler for the API, output feeds, and SPA.
func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}

	s := &server{Deps: d, limiter: newLoginLimiter(d.Clock)}

	main := s.routes()
	external := s.externalHandler()

	return securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isExternalPath(r.URL.Path) {
			external.ServeHTTP(w, r)

			return
		}

		main.ServeHTTP(w, r)
	}))
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	s.apiRoutes(mux)
	mux.Handle("GET /rss/{file}", withTimeout(http.HandlerFunc(s.handleRSS)))
	mux.Handle("/rss/", http.NotFoundHandler())
	mux.Handle("GET /healthz", withTimeout(http.HandlerFunc(handleHealth)))
	spa := http.NewServeMux()
	spa.Handle("GET /", withTimeout(http.HandlerFunc(s.handleStatic)))
	mux.Handle("/", spa)

	return mux
}

func (s *server) apiRoutes(mux *http.ServeMux) {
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
	api("POST /api/scripts/{id}/run", s.handleRunScript)
	api("GET /api/scripts/{id}/runs", s.handleListRuns)
	api("GET /api/scripts/{id}/runs/{run_id}", s.handleGetRun)
	api("GET /api/scripts/{id}/cache", s.handleListCache)
	api("GET /api/scripts/{id}/cache/{entry_id}", s.handleGetCacheEntry)
	api("POST /api/scripts/{id}/cache/delete", s.handleDeleteCacheEntries)
	mux.Handle("POST /api/trial", s.requireSession(s.checkCSRF(http.HandlerFunc(s.handleTrial))))
	api("GET /api/settings", s.handleGetSettings)
	api("PUT /api/settings", s.handleSaveSettings)
	api("GET /api/script-docs", s.handleScriptDocs)
	api("GET /api/tokens", s.handleListTokens)
	api("POST /api/tokens", s.handleCreateToken)
	api("DELETE /api/tokens/{id}", s.handleDeleteToken)
	api("GET /api/api-docs", handleAPIDocs)
	api("/api", s.handleAPINotFound)
	api("/api/", s.handleAPINotFound)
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
