package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

// RunNow makes an active idle script due no later than now.
func (s *Service) RunNow(ctx context.Context, id string) error {
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		now := s.Clock.Now().UnixMilli()
		result, err := tx.ExecContext(ctx, `
			UPDATE jobs SET next_run_at = min(coalesce(next_run_at, ?), ?)
			WHERE script_id = ? AND state = ?
			  AND EXISTS (SELECT 1 FROM scripts WHERE id = ? AND status = ?)`,
			now, now, id, jobIdle, id, scriptActive)
		if err != nil {
			return err
		}

		count, err := result.RowsAffected()
		if err != nil {
			return err
		}

		if count == 1 {
			return nil
		}

		return runNowError(ctx, tx, id)
	})
	if err != nil {
		return fmt.Errorf("run script: %w", err)
	}

	return nil
}

func runNowError(ctx context.Context, tx *sql.Tx, id string) error {
	var status, state string
	err := tx.QueryRowContext(ctx, `
		SELECT s.status, j.state FROM scripts s JOIN jobs j ON j.script_id = s.id
		WHERE s.id = ?`, id).Scan(&status, &state)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return apperr.ErrNotFound
	case err != nil:
		return err
	case status == scriptPaused:
		return apperr.Conflict("script is paused")
	case state == jobRunning:
		return apperr.Conflict("script is running")
	default:
		return fmt.Errorf("unexpected script status %q and job state %q", status, state)
	}
}
