package runner

import (
	"context"
	"database/sql"
)

// historySize is the number of scheduled runs kept per script.
const historySize = 50

type runRecord struct {
	ID, ScriptID, Status, Error, Logs string
	StartedAt, FinishedAt             int64
	ItemCount                         *int
}

func recordRun(ctx context.Context, tx *sql.Tx, run runRecord) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO runs
		(id, script_id, started_at, finished_at, status, error, logs, item_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.ScriptID, run.StartedAt, run.FinishedAt, run.Status, run.Error, run.Logs, run.ItemCount)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `DELETE FROM runs WHERE script_id = ? AND id NOT IN
		(SELECT id FROM runs WHERE script_id = ? ORDER BY started_at DESC, id DESC LIMIT ?)`,
		run.ScriptID, run.ScriptID, historySize)

	return err
}
