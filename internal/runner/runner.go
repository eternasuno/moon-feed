// Package runner executes Lua feed scripts and publishes scheduled results.
package runner

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/worker"
)

// Engine executes a script with the parent-side host services.
type Engine interface {
	Run(ctx context.Context, host worker.ParentHost, start worker.Start) sandbox.Result
}

// LanguageModel answers ctx.llm prompts and reports dispatched calls.
type LanguageModel interface {
	Chat(ctx context.Context, req model.LLMRequest) (reply string, usage model.LLMUsage, err error)
}

// LLMCalls tracks the shared daily token quota and records dispatched calls.
type LLMCalls interface {
	Exceeded(ctx context.Context) (bool, error)
	Record(ctx context.Context, scriptID string, usage model.LLMUsage, callErr error) error
}

// Limits holds the effective resource limits for a script execution.
type Limits struct {
	Timeout     time.Duration
	MemoryBytes uint64
	CacheBytes  int64
}

// Claim is the configuration snapshot for a single scheduled run.
type Claim struct {
	ScriptID, RunID, Code string
	StartedAt             int64
	Feeds                 []model.Feed
	Limits                Limits
}

// Runner executes scheduled and trial runs using the same sandbox and renderer.
type Runner struct {
	DB       *store.DB
	Clock    clock.Clock
	NewID    ids.NewID
	Settings *settings.Service
	// Engine runs one script; production uses worker.Client.
	Engine Engine
	// AllowPrivate is passed to the worker's egress-guarded HTTP client.
	AllowPrivate bool
	LLM          LanguageModel
	LLMCalls     LLMCalls
	Cache        *cache.Store
	Gate         *Gate
	AppURL       string
}

// Run executes a claim whose gate slot is held by the caller. Only database errors are fatal.
func (r *Runner) Run(ctx context.Context, claim Claim) error {
	host := scriptHost{runner: r, claim: claim, touched: make(map[string]struct{}), logs: []string{}}
	result := r.execute(ctx, claim.Code, &host)
	if host.dbErr != nil {
		return host.dbErr
	}

	if ctx.Err() != nil {
		return nil //nolint:nilerr // Shutdown leaves the claim for recovery.
	}

	err := r.finalize(ctx, &host, result)
	if ctx.Err() != nil {
		return nil //nolint:nilerr // Shutdown leaves the claim for recovery.
	}

	return err
}

type execution struct {
	feed  *rss.Channel
	xml   []byte
	built time.Time
	err   error
}

func (r *Runner) execute(ctx context.Context, code string, host *scriptHost) (result execution) {
	cfg := r.Settings.Get()
	host.secrets = cfg
	limit := host.claim.Limits.Timeout
	deadline := r.Clock.Now().Add(limit)
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	timedCtx := runCtx
	switch r.Clock.(type) {
	case clock.Real, *clock.Real:
		timedCtx = wallDeadline{Context: runCtx, at: deadline}
	}

	timer := r.Clock.After(limit)
	go cancelOnDeadline(runCtx, timer, cancel)
	defer func() {
		if !r.Clock.Now().Before(deadline) || errors.Is(context.Cause(runCtx), context.DeadlineExceeded) {
			result = execution{err: errors.New("run deadline exceeded")}
		}
	}()

	start := r.workerStart(timedCtx, code, host.claim, cfg)
	run := r.Engine.Run(timedCtx, host, start)
	if run.Err != nil {
		return execution{err: redactRunError(ctx, host.claim.ScriptID, cfg, run.Err)}
	}

	return r.render(host.claim.ScriptID, run.Value)
}

func (r *Runner) workerStart(ctx context.Context, code string, claim Claim, cfg settings.Settings) worker.Start {
	limits := sandbox.DefaultLimits
	limits.Memory = claim.Limits.MemoryBytes
	cfg.LLMAPIKey = ""
	start := worker.Start{
		Code: code, Limits: limits, Feeds: claim.Feeds, Settings: cfg, AllowPrivate: r.AllowPrivate,
	}
	if deadline, ok := ctx.Deadline(); ok {
		start.HasDeadline = true
		start.DeadlineUnixMilli = deadline.UnixMilli()
	}

	return start
}

func redactRunError(ctx context.Context, scriptID string, cfg settings.Settings, err error) error {
	var engineErr *worker.EngineError
	if errors.As(err, &engineErr) {
		slog.WarnContext(ctx, "script worker failed", "script_id", scriptID,
			"diagnostics", cfg.Redact(engineErr.Diagnostics))
	}

	return errors.New(cfg.Redact(err.Error()))
}

func (r *Runner) render(scriptID string, value any) execution {
	feed, err := rss.Validate(value)
	if err != nil {
		return execution{err: err}
	}

	built := r.Clock.Now()
	xml, err := rss.Render(feed, r.AppURL+"/rss/"+scriptID+".xml", built)
	if err != nil {
		return execution{err: err}
	}

	return execution{feed: &feed, xml: xml, built: built}
}

// golua uses a wall-clock deadline to interrupt CPU-only scripts.
type wallDeadline struct {
	context.Context
	at time.Time
}

func (d wallDeadline) Deadline() (time.Time, bool) {
	if parent, ok := d.Context.Deadline(); ok && parent.Before(d.at) {
		return parent, true
	}

	return d.at, true
}

func cancelOnDeadline(ctx context.Context, timer <-chan time.Time, cancel context.CancelCauseFunc) {
	select {
	case <-timer:
		cancel(context.DeadlineExceeded)
	case <-ctx.Done():
	}
}
