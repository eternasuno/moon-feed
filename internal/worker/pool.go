package worker

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

const (
	workerCount = 8
	idlePoll    = 30 * time.Second
	dbRetry     = time.Second
)

// Pool claims and runs queued jobs with the current concurrency setting.
type Pool struct {
	DB       *store.DB
	Clock    clock.Clock
	NewID    ids.NewID
	Exec     Executor
	Settings func() settings.Settings
	Logger   *slog.Logger

	workers sync.WaitGroup
	mu      sync.Mutex
	active  int
	queue   chan struct{}
	slots   chan struct{}
}

// Recover clears claims left by the previous process. Call it before Start.
func (p *Pool) Recover(ctx context.Context) error {
	return p.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET claimed_at = NULL`)

		return err
	})
}

// Start launches the workers for the lifetime of ctx.
func (p *Pool) Start(ctx context.Context) {
	p.mu.Lock()
	p.queue = make(chan struct{})
	p.slots = make(chan struct{})
	p.mu.Unlock()

	for range workerCount {
		p.workers.Go(func() { p.work(ctx) })
	}
}

// Notify wakes workers after jobs arrive or settings change.
func (p *Pool) Notify() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.queue != nil {
		close(p.queue)
		p.queue = make(chan struct{})
	}
}

// Wait joins all the workers after the context passed to Start is canceled.
func (p *Pool) Wait() {
	p.workers.Wait()
}

// RunOne claims, executes and commits one job without taking a pool slot.
func (p *Pool) RunOne(ctx context.Context) (bool, error) {
	claim, err := p.Claim(ctx)
	if err != nil || claim == nil {
		return false, err
	}

	return p.execute(ctx, claim)
}

func (p *Pool) execute(ctx context.Context, claim *Claim) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	runCtx, cancel := context.WithTimeout(ctx, sandbox.DefaultLimits.Timeout)
	res := p.Exec.Run(runCtx, claim.Request)
	cancel()
	for _, line := range res.Logs {
		p.Logger.Info("script log", "feed_id", claim.FeedID, "job_id", claim.JobID, "line", line)
	}

	if res.Status == item.StatusFailed {
		p.Logger.Warn("script failed", "feed_id", claim.FeedID, "job_id", claim.JobID, "error", res.Error)
	}

	if err := ctx.Err(); err != nil {
		return false, err
	}

	return p.Commit(ctx, claim, res)
}

func (p *Pool) work(ctx context.Context) {
	for {
		queue, ok := p.acquire(ctx)
		if !ok {
			return
		}

		claim, err := p.Claim(ctx)
		if err == nil && claim != nil {
			_, err = p.execute(ctx, claim)
		}

		p.release()

		if !p.awaitWork(ctx, queue, claim, err) {
			return
		}
	}
}

func (p *Pool) awaitWork(ctx context.Context, queue <-chan struct{}, claim *Claim, err error) bool {
	if ctx.Err() != nil {
		return false
	}

	delay := idlePoll
	switch {
	case err != nil:
		p.Logger.Warn("worker database error", "error", err)
		delay = dbRetry
		queue = nil
	case claim != nil:
		return true
	}

	select {
	case <-ctx.Done():
		return false
	case <-queue:
		return true
	case <-p.Clock.After(delay):
		return true
	}
}

func (p *Pool) acquire(ctx context.Context) (<-chan struct{}, bool) {
	for ctx.Err() == nil {
		p.mu.Lock()
		queue, slots := p.queue, p.slots
		if p.active < p.Settings().Global.WorkerConcurrency {
			p.active++
			p.mu.Unlock()

			// Observe notifications from before the claim through the idle wait.
			return queue, true
		}

		p.mu.Unlock()

		select {
		case <-ctx.Done():
		case <-queue:
		case <-slots:
		}
	}

	return nil, false
}

func (p *Pool) release() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.active--
	close(p.slots)
	p.slots = make(chan struct{})
}
