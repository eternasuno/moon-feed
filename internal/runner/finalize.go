package runner

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/worker"
)

var errOutputTooLarge = errors.New("rendered RSS is too large to store")

func (r *Runner) finalize(ctx context.Context, host *scriptHost, result worker.Result) error {
	logs, _ := json.Marshal(host.logs)
	claim := host.claim
	run := runRecord{
		ID: claim.RunID, ScriptID: claim.ScriptID, Status: "succeeded", Logs: string(logs),
		StartedAt: claim.StartedAt, FinishedAt: r.Clock.Now().UnixMilli(),
	}
	if result.Err != nil {
		run.Status, run.Error = "failed", errorMessage(result.Err)
	} else {
		run.ItemCount = new(result.ItemCount)
	}

	err := r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		return r.finish(ctx, tx, run, result, host.touched)
	})
	if errors.Is(err, errOutputTooLarge) {
		run.Status, run.Error, run.ItemCount = "failed", errOutputTooLarge.Error(), nil
		err = r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
			return r.finish(ctx, tx, run, worker.Result{}, nil)
		})
	}

	if err != nil {
		return fmt.Errorf("finalize script %s: %w", claim.ScriptID, err)
	}

	return nil
}

// FinishFailed finishes a failed run in the caller's write transaction without publishing output.
func (r *Runner) FinishFailed(ctx context.Context, tx *sql.Tx, scriptID, runID string, startedAt, finishedAt int64, cause error) error {
	run := runRecord{
		ID: runID, ScriptID: scriptID, StartedAt: startedAt, FinishedAt: finishedAt,
		Status: "failed", Error: errorMessage(cause), Logs: "[]",
	}

	return r.finish(ctx, tx, run, worker.Result{}, nil)
}

func (r *Runner) finish(ctx context.Context, tx *sql.Tx, run runRecord, result worker.Result, touched map[string]struct{}) error {
	succeeded := run.Status == "succeeded"
	update, err := tx.ExecContext(ctx, `UPDATE jobs SET state = 'idle', run_id = NULL, started_at = NULL,
		next_run_at = (SELECT CASE WHEN status = 'active' THEN ? + coalesce(interval_min,
			(SELECT value FROM settings WHERE key = 'default_interval_min')) * ? END FROM scripts WHERE id = jobs.script_id),
		last_success_at = CASE WHEN ? THEN ? ELSE last_success_at END
		WHERE script_id = ? AND state = 'running' AND run_id = ?`,
		run.FinishedAt, time.Minute.Milliseconds(), succeeded, run.FinishedAt, run.ScriptID, run.ID)
	if err != nil {
		return err
	}

	matched, err := update.RowsAffected()
	if err != nil {
		return err
	}

	if matched == 0 {
		slog.InfoContext(ctx, "run result discarded: script deleted or run no longer owned",
			"script_id", run.ScriptID, "run_id", run.ID)

		return nil
	}

	if succeeded {
		if err := r.publish(ctx, tx, run, result, touched); err != nil {
			return err
		}
	}

	return recordRun(ctx, tx, run)
}

func (r *Runner) publish(ctx context.Context, tx *sql.Tx, run runRecord, result worker.Result, touched map[string]struct{}) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (script_id) DO UPDATE SET xml = excluded.xml, etag = excluded.etag, built_at = excluded.built_at`,
		r.NewID(), run.ScriptID, string(result.XML), rss.ETag(result.XML), result.Built.UnixMilli())
	if cache.IsSQLiteTooBig(err) {
		return errOutputTooLarge
	}

	if err != nil {
		return err
	}

	return cache.MarkAndSweep(ctx, tx, run.ScriptID, run.ID, slices.Collect(maps.Keys(touched)))
}
