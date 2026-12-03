// Package scheduler claims and starts due feed scripts.
package scheduler

import (
	"context"
	"database/sql"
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

const interruptedReason = "interrupted by restart"

// Recover finishes runs interrupted by a previous shutdown and records them as failed.
func (s *Scheduler) Recover(ctx context.Context) error {
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		now := s.Clock.Now().UnixMilli()
		interrupted, err := interruptedRuns(ctx, tx)
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `UPDATE scripts SET last_status = ?, last_error = ?, last_logs = '[]',
			last_finished_at = ?, next_run_at = ? + coalesce(interval_min, ?) * ?
			WHERE next_run_at IS NULL AND last_started_at IS NOT NULL`,
			"failed", interruptedReason, now, now, s.Runner.Settings.Get().DefaultIntervalMin, time.Minute.Milliseconds())
		if err != nil {
			return err
		}

		for _, run := range interrupted {
			run.ID, run.FinishedAt = s.Runner.NewID(), now
			if err := runner.RecordRun(ctx, tx, run); err != nil {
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

func interruptedRuns(ctx context.Context, tx *sql.Tx) ([]runner.RunRecord, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, last_started_at FROM scripts
		WHERE next_run_at IS NULL AND last_started_at IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var runs []runner.RunRecord
	for rows.Next() {
		run := runner.RunRecord{Status: "failed", Error: interruptedReason, Logs: "[]"}
		if err := rows.Scan(&run.ScriptID, &run.StartedAt); err != nil {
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
