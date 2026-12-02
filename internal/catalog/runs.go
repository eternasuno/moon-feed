package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

// RunSummary is one scheduled run in a script's history. ItemCount is nil for failed runs.
type RunSummary struct {
	ID         string `json:"id"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	ItemCount  *int   `json:"item_count"`
}

// RunDetail adds the run's logs.
type RunDetail struct {
	RunSummary
	Logs []string `json:"logs"`
}

// ListRuns returns the script's retained runs, newest first.
func (s *Service) ListRuns(ctx context.Context, scriptID string) ([]RunSummary, error) {
	var runs []RunSummary
	err := s.DB.ReadTx(ctx, func(tx *sql.Tx) error {
		if err := requireScript(ctx, tx, scriptID); err != nil {
			return err
		}

		rows, err := tx.QueryContext(ctx, `SELECT id, started_at, finished_at, status, error, item_count
			FROM runs WHERE script_id = ? ORDER BY started_at DESC, id DESC`, scriptID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()

		runs = []RunSummary{}
		for rows.Next() {
			var run RunSummary
			if err := rows.Scan(&run.ID, &run.StartedAt, &run.FinishedAt, &run.Status, &run.Error, &run.ItemCount); err != nil {
				return err
			}

			runs = append(runs, run)
		}

		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}

	return runs, nil
}

// GetRun returns one run of the script with its logs.
func (s *Service) GetRun(ctx context.Context, scriptID, runID string) (RunDetail, error) {
	var run RunDetail
	var logs string
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id, started_at, finished_at, status, error, item_count, logs
		FROM runs WHERE script_id = ? AND id = ?`, scriptID, runID).Scan(
		&run.ID, &run.StartedAt, &run.FinishedAt, &run.Status, &run.Error, &run.ItemCount, &logs)
	if errors.Is(err, sql.ErrNoRows) {
		return RunDetail{}, apperr.ErrNotFound
	}

	if err == nil {
		err = json.Unmarshal([]byte(logs), &run.Logs)
	}

	if err != nil {
		return RunDetail{}, fmt.Errorf("get run: %w", err)
	}

	return run, nil
}

func requireScript(ctx context.Context, tx *sql.Tx, id string) error {
	var found string
	err := tx.QueryRowContext(ctx, `SELECT id FROM scripts WHERE id = ?`, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.ErrNotFound
	}

	return err
}
