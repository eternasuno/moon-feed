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

// Fetcher supplies the current feed for a subscription snapshot.
type Fetcher interface {
	Fetch(ctx context.Context, sub model.Subscription) (model.Feed, error)
}

// WebFetcher performs ctx.fetch requests.
type WebFetcher interface {
	Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error)
}

// LanguageModel answers ctx.llm prompts and reports the tokens used.
type LanguageModel interface {
	Chat(ctx context.Context, req model.LLMRequest) (reply string, tokens int64, err error)
}

// TokenUsage tracks the shared daily token quota. Its errors are database errors.
type TokenUsage interface {
	Exceeded(ctx context.Context) (bool, error)
	Add(ctx context.Context, tokens int64) error
}

// Claim is the configuration snapshot for a single scheduled run.
type Claim struct {
	ScriptID, RunID, Code string
	StartedAt             int64
	Subscriptions         []model.Subscription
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
	Usage    TokenUsage
	Cache    *cache.Store
	Gate     *Gate
	AppURL   string
}

// Run executes a claim whose gate slot is held by the caller. Only database errors are fatal.
func (r *Runner) Run(ctx context.Context, claim Claim) error {
	host := scriptHost{runner: r, claim: claim, touched: make(map[string]struct{}), logs: []string{}}
	result := r.execute(ctx, claim.Code, &host)
	if ctx.Err() != nil {
		return nil //nolint:nilerr // Shutdown leaves the claim for recovery.
	}

	if host.dbErr != nil {
		return host.dbErr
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
	host.maxInputBytes = cfg.MaxInputBytes
	host.maxEntryBytes = cfg.CacheMaxEntryBytes
	limit := time.Duration(cfg.RunDeadlineSec) * time.Second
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
	limits.MaxEntryBytes = cfg.CacheMaxEntryBytes
	limits.MaxOutputBytes = cfg.MaxOutputBytes
	run := sandbox.Run(timedCtx, code, host, limits)
	if run.Err != nil {
		return execution{err: errors.New(cfg.Redact(run.Err.Error()))}
	}

	return r.render(host.claim.ScriptID, run.Value, cfg.MaxOutputBytes)
}

func (r *Runner) render(scriptID string, value any, maxBytes int) execution {
	feed, err := rss.Validate(value)
	if err != nil {
		return execution{err: err}
	}

	built := r.Clock.Now()
	xml, err := rss.Render(feed, r.AppURL+"/rss/"+scriptID+".xml", built, maxBytes)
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
