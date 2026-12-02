package runner

import (
	"context"
	"database/sql"
)

// HistorySize is the number of scheduled runs kept per script.
const HistorySize = 50

// RunRecord is one finished scheduled run. ItemCount is nil for failed runs.
type RunRecord struct {
	ID, ScriptID, Status, Error, Logs string
	StartedAt, FinishedAt             int64
	ItemCount                         *int
}

// RecordRun inserts a run into the script's history and drops runs beyond HistorySize.
// It writes nothing when the script no longer exists.
func RecordRun(ctx context.Context, tx *sql.Tx, run RunRecord) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO runs
		(id, script_id, started_at, finished_at, status, error, logs, item_count)
		SELECT ?, id, ?, ?, ?, ?, ?, ? FROM scripts WHERE id = ?`,
		run.ID, run.StartedAt, run.FinishedAt, run.Status, run.Error, run.Logs, run.ItemCount, run.ScriptID)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `DELETE FROM runs WHERE script_id = ? AND id NOT IN
		(SELECT id FROM runs WHERE script_id = ? ORDER BY started_at DESC, id DESC LIMIT ?)`,
		run.ScriptID, run.ScriptID, HistorySize)

	return err
}
