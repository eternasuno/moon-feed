// Package scheduler claims and starts due feed scripts.
package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/store"
)

const pollInterval = 5 * time.Minute

// Scheduler polls the database and dispatches runs under the shared gate.
type Scheduler struct {
	DB     *store.DB
	Clock  clock.Clock
	Runner *runner.Runner
	Gate   *runner.Gate
}

// Recover finishes runs interrupted by a previous shutdown.
func (s *Scheduler) Recover(ctx context.Context) error {
	now := s.Clock.Now().UnixMilli()
	_, err := s.DB.Write.ExecContext(ctx, `UPDATE scripts SET last_status = ?, last_error = ?,
		last_finished_at = ?, next_run_at = ? + interval_min * ?
		WHERE next_run_at IS NULL AND last_started_at IS NOT NULL`,
		"failed", "interrupted by restart", now, now, time.Minute.Milliseconds())
	if err != nil {
		return fmt.Errorf("recover interrupted scripts: %w", err)
	}

	return nil
}

// Run polls immediately, then every five minutes until shutdown or a database failure.
func (s *Scheduler) Run(ctx context.Context) error {
	runCtx, cancel := context.WithCancelCause(ctx)
	var active sync.WaitGroup
	defer func() {
		cancel(nil)
		active.Wait()
	}()

	for runCtx.Err() == nil {
		if err := s.poll(runCtx, cancel, &active); err != nil {
			cancel(err)

			break
		}

		select {
		case <-runCtx.Done():
		case <-s.Clock.After(pollInterval):
		}
	}

	if ctx.Err() != nil {
		return nil
	}

	return context.Cause(runCtx)
}

func (s *Scheduler) poll(ctx context.Context, cancel context.CancelCauseFunc, active *sync.WaitGroup) error {
	due, err := s.dueScripts(ctx)
	if err != nil {
		return err
	}

	for _, id := range due {
		if err := s.Gate.Acquire(ctx); err != nil {
			return err
		}

		claim, err := s.claim(ctx, id)
		if err != nil {
			s.Gate.Release()

			return err
		}

		if claim == nil {
			s.Gate.Release()

			continue
		}

		active.Go(func() { s.runClaim(ctx, cancel, *claim) })
	}

	return nil
}

func (s *Scheduler) runClaim(ctx context.Context, cancel context.CancelCauseFunc, claim runner.Claim) {
	defer s.Gate.Release()
	if err := s.Runner.Run(ctx, claim); err != nil {
		cancel(err)
	}
}
