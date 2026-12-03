package runner

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/rss"
)

func (r *Runner) finalize(ctx context.Context, host *scriptHost, result execution) error {
	logs, _ := json.Marshal(host.logs)
	id := host.claim.ScriptID
	err := r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		finished := r.Clock.Now().UnixMilli()
		if result.err != nil {
			_, err := tx.ExecContext(ctx, `UPDATE scripts SET last_status = ?, last_error = ?, last_logs = ? WHERE id = ?`,
				"failed", errorMessage(result.err), string(logs), id)
			if err != nil {
				return err
			}
		} else if err := r.publish(ctx, tx, host, result, finished, string(logs)); err != nil {
			return err
		}

		_, err := tx.ExecContext(ctx, `UPDATE scripts SET last_finished_at = ?, next_run_at = ? + coalesce(interval_min, ?) * ?
			WHERE id = ?`, finished, finished, r.Settings.Get().DefaultIntervalMin, time.Minute.Milliseconds(), id)
		if err != nil {
			return err
		}

		return RecordRun(ctx, tx, runRecord(host.claim, result, finished, string(logs)))
	})
	if err != nil {
		return fmt.Errorf("finalize script %s: %w", id, err)
	}

	return nil
}

func runRecord(claim Claim, result execution, finished int64, logs string) RunRecord {
	run := RunRecord{
		ID: claim.RunID, ScriptID: claim.ScriptID, Status: "succeeded", Logs: logs,
		StartedAt: claim.StartedAt, FinishedAt: finished,
	}
	if result.err != nil {
		run.Status, run.Error = "failed", errorMessage(result.err)
	} else {
		run.ItemCount = new(len(result.feed.Items))
	}

	return run
}

func (r *Runner) publish(ctx context.Context, tx *sql.Tx, host *scriptHost, result execution, finished int64, logs string) error {
	id := host.claim.ScriptID
	_, err := tx.ExecContext(ctx, `UPDATE scripts SET last_status = ?, last_success_at = ?, last_error = ?, last_logs = ? WHERE id = ?`,
		"succeeded", finished, "", logs, id)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO outputs (id, script_id, xml, etag, built_at)
		SELECT ?, id, ?, ?, ? FROM scripts WHERE id = ?
		ON CONFLICT (script_id) DO UPDATE SET xml = excluded.xml, etag = excluded.etag, built_at = excluded.built_at`,
		r.NewID(), string(result.xml), rss.ETag(result.xml), result.built.UnixMilli(), id)
	if err != nil {
		return err
	}

	return cache.MarkAndSweep(ctx, tx, id, host.claim.RunID, slices.Collect(maps.Keys(host.touched)))
}
