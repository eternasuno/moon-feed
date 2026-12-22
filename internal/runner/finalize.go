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

type runPublication struct {
	xml     []byte
	etag    string
	touched []string
}

func (r *Runner) finalize(ctx context.Context, host *scriptHost, result worker.Result) error {
	logs, _ := json.Marshal(host.logs)
	claim := host.claim
	run := runRecord{
		ID: claim.RunID, ScriptID: claim.ScriptID, Status: "succeeded", Logs: string(logs),
		StartedAt: claim.StartedAt, FinishedAt: r.Clock.Now().UnixMilli(),
	}
	var publication runPublication
	if result.Err != nil {
		run.Status, run.Error = "failed", errorMessage(result.Err)
	} else {
		run.ItemCount = new(result.ItemCount)
		publication = runPublication{
			xml: result.XML, etag: rss.ETag(result.XML),
			touched: slices.Collect(maps.Keys(host.touched)),
		}
	}

	err := r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		return r.finish(ctx, tx, run, publication)
	})
	if errors.Is(err, errOutputTooLarge) || errors.Is(err, rss.ErrNotRendered) {
		run.Status, run.Error, run.ItemCount = "failed", err.Error(), nil
		err = r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
			return r.finish(ctx, tx, run, runPublication{})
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

	return r.finish(ctx, tx, run, runPublication{})
}

func (r *Runner) finish(ctx context.Context, tx *sql.Tx, run runRecord, publication runPublication) error {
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
		if err := r.publish(ctx, tx, run, publication); err != nil {
			return err
		}
	}

	return recordRun(ctx, tx, run)
}

func (r *Runner) publish(ctx context.Context, tx *sql.Tx, run runRecord, publication runPublication) error {
	var unchanged bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM outputs WHERE script_id = ? AND etag = ?)`,
		run.ScriptID, publication.etag).Scan(&unchanged)
	if err != nil {
		return err
	}

	if !unchanged {
		if err := r.replaceOutput(ctx, tx, run, publication); err != nil {
			return err
		}
	}

	return cache.MarkAndSweep(ctx, tx, run.ScriptID, run.ID, publication.touched)
}

func (r *Runner) replaceOutput(ctx context.Context, tx *sql.Tx, run runRecord, publication runPublication) error {
	xml, err := rss.Stamp(publication.xml, time.UnixMilli(run.FinishedAt))
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (script_id) DO UPDATE SET xml = excluded.xml, etag = excluded.etag, built_at = excluded.built_at`,
		r.NewID(), run.ScriptID, xml, publication.etag, run.FinishedAt)
	if cache.IsSQLiteTooBig(err) {
		return errOutputTooLarge
	}

	return err
}
