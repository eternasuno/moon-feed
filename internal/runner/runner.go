// Package runner executes Lua feed scripts and publishes scheduled results.
package runner

import (
	"context"
	"errors"
	"time"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

// Fetcher supplies the current feed for a feed snapshot.
type Fetcher interface {
	Fetch(ctx context.Context, feed model.Feed) (model.FeedData, error)
}

// WebFetcher performs ctx.fetch requests.
type WebFetcher interface {
	Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error)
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
	Fetcher  Fetcher
	Web      WebFetcher
	LLM      LanguageModel
	LLMCalls LLMCalls
	Cache    *cache.Store
	Gate     *Gate
	AppURL   string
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

	limits := sandbox.DefaultLimits
	limits.Memory = host.claim.Limits.MemoryBytes
	run := sandbox.Run(timedCtx, code, host, limits)
	if run.Err != nil {
		return execution{err: errors.New(cfg.Redact(run.Err.Error()))}
	}

	return r.render(host.claim.ScriptID, run.Value)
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
