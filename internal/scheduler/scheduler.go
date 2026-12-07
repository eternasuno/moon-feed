// Package scheduler claims and starts due feed scripts.
package scheduler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/store"
)

const pollInterval = 5 * time.Minute

// LLMCalls removes expired call records.
type LLMCalls interface {
	Prune(ctx context.Context) error
}

// Scheduler polls the database and dispatches runs under the shared gate.
type Scheduler struct {
	DB       *store.DB
	Clock    clock.Clock
	Runner   *runner.Runner
	LLMCalls LLMCalls
}

const interruptedReason = "interrupted by restart"

// Recover finishes runs interrupted by a previous shutdown and records them as failed.
func (s *Scheduler) Recover(ctx context.Context) error {
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		now := s.Clock.Now().UnixMilli()
		interrupted, err := interruptedRuns(ctx, tx)
		if err != nil {
			return err
		}

		cause := errors.New(interruptedReason)
		for _, run := range interrupted {
			if err := s.Runner.FinishFailed(ctx, tx, run.ScriptID, run.RunID, run.StartedAt, now, cause); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("recover interrupted scripts: %w", err)
	}

	return nil
}

type interruptedRun struct {
	ScriptID, RunID string
	StartedAt       int64
}

func interruptedRuns(ctx context.Context, tx *sql.Tx) ([]interruptedRun, error) {
	rows, err := tx.QueryContext(ctx, `SELECT script_id, run_id, started_at FROM jobs WHERE state = 'running'`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var runs []interruptedRun
	for rows.Next() {
		var run interruptedRun
		if err := rows.Scan(&run.ScriptID, &run.RunID, &run.StartedAt); err != nil {
			return nil, err
		}

		runs = append(runs, run)
	}

	return runs, rows.Err()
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
	if err := s.LLMCalls.Prune(ctx); err != nil {
		return fmt.Errorf("prune LLM calls: %w", err)
	}

	due, err := s.dueScripts(ctx)
	if err != nil {
		return err
	}

	for _, id := range due {
		if err := s.Runner.Gate.Acquire(ctx); err != nil {
			return err
		}

		claim, err := s.claim(ctx, id)
		if err != nil {
			s.Runner.Gate.Release()

			return err
		}

		if claim == nil {
			s.Runner.Gate.Release()

			continue
		}

		active.Go(func() { s.runClaim(ctx, cancel, *claim) })
	}

	return nil
}

func (s *Scheduler) runClaim(ctx context.Context, cancel context.CancelCauseFunc, claim runner.Claim) {
	defer s.Runner.Gate.Release()
	if err := s.Runner.Run(ctx, claim); err != nil {
		cancel(err)
	}
}
