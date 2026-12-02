// Package httpapi serves the admin REST API, the output RSS and the SPA.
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

type subscriptions interface {
	ListSubscriptions(context.Context) ([]catalog.Subscription, error)
	GetSubscription(context.Context, string) (catalog.Subscription, error)
	CreateSubscription(context.Context, catalog.SubscriptionInput) (catalog.Subscription, error)
	UpdateSubscription(context.Context, string, catalog.SubscriptionPatch) (catalog.Subscription, error)
	DeleteSubscription(context.Context, string) error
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
	Config        config.Config
	Subscriptions subscriptions
	Scripts       scripts
	Settings      preferences
	Trial         trialRunner
	Outputs       outputReader
	Clock         clock.Clock
	Static        fs.FS // Root of the built SPA (contains index.html).
	Logger        *slog.Logger
}

// Server holds the dependencies of the handlers.
type Server struct {
	Deps
	limiter *loginLimiter
}

// New returns the HTTP handler.
func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}

	s := &Server{Deps: d, limiter: newLoginLimiter(d.Clock)}

	return s.securityHeaders(s.routes())
}

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("POST /api/login", withTimeout(s.checkCSRF(http.HandlerFunc(s.handleLogin)), requestTimeout))

	api := func(pattern string, h http.HandlerFunc) {
		mux.Handle(pattern, withTimeout(s.requireSession(s.checkCSRF(h)), requestTimeout))
	}
	api("POST /api/logout", s.handleLogout)
	api("GET /api/session", s.handleSession)
	api("GET /api/subscriptions", s.handleListSubscriptions)
	api("GET /api/subscriptions/{id}", s.handleGetSubscription)
	api("DELETE /api/subscriptions/{id}", s.handleDeleteSubscription)
	mux.Handle("POST /api/subscriptions", s.subscriptionWrite(s.handleCreateSubscription))
	mux.Handle("PATCH /api/subscriptions/{id}", s.subscriptionWrite(s.handleUpdateSubscription))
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
	api("GET /api/script-docs", s.handleScriptDocs)
	api("/api", s.handleAPINotFound)
	api("/api/", s.handleAPINotFound)

	mux.Handle("GET /rss/{file}", withTimeout(http.HandlerFunc(s.handleRSS), requestTimeout))
	mux.Handle("GET /healthz", withTimeout(http.HandlerFunc(s.handleHealth), requestTimeout))
	spa := http.NewServeMux()
	spa.Handle("GET /", withTimeout(http.HandlerFunc(s.handleStatic), requestTimeout))
	mux.Handle("/", spa)

	return mux
}

func (s *Server) subscriptionWrite(h http.HandlerFunc) http.Handler {
	return s.requireSession(s.checkCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		timeout := time.Duration(s.Settings.Get().FetchTimeoutSec) * time.Second
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		// Allow the handler to send the upstream error after the fetch deadline.
		deadline, _ := ctx.Deadline()
		_ = http.NewResponseController(w).SetWriteDeadline(deadline.Add(requestTimeout))
		h.ServeHTTP(w, r.WithContext(ctx))
	})))
}

func withTimeout(h http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		// The server has no global write timeout so trial runs can use their own deadline.
		deadline, _ := ctx.Deadline()
		_ = http.NewResponseController(w).SetWriteDeadline(deadline)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}
