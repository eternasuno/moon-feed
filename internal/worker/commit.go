package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

// Commit writes a result and removes its job in one transaction. It reports
// whether the job still existed and its result was written.
func (p *Pool) Commit(ctx context.Context, claim *Claim, res sandbox.Result) (bool, error) {
	var committed bool
	err := p.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		var trackedID, input string
		err := tx.QueryRowContext(ctx, `DELETE FROM jobs WHERE id = ? RETURNING tracked_item_id, input_json`,
			claim.JobID).Scan(&trackedID, &input)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("delete job: %w", err)
		}

		content, err := outputJSON(input, res)
		if err != nil {
			return err
		}

		committed = true

		return p.writeOutput(ctx, tx, trackedID, content, res)
	})
	if err != nil {
		return false, fmt.Errorf("commit job %s: %w", claim.JobID, err)
	}

	return committed, nil
}

func outputJSON(input string, res sandbox.Result) (string, error) {
	content := res.Output
	if res.Status != item.StatusProcessed {
		// Decode into a fresh item so omitted input fields cannot inherit result fields.
		var upstream item.Item
		if err := json.Unmarshal([]byte(input), &upstream); err != nil {
			return "", fmt.Errorf("decode job input: %w", err)
		}

		content = item.Truncate(upstream)
	}

	encoded, err := json.Marshal(item.Sanitize(content))

	return string(encoded), err
}

func (p *Pool) writeOutput(ctx context.Context, tx *sql.Tx, trackedID, content string, res sandbox.Result) error {
	now := clock.Millis(p.Clock.Now())
	var message any
	if res.Status == item.StatusFailed {
		message = res.Error
		result, err := tx.ExecContext(ctx, `UPDATE output_items SET item_json = ?, error = ?, updated_at = ?
			WHERE tracked_item_id = ? AND status = ?`, content, res.Error, now, trackedID, item.StatusFailed)
		if err != nil {
			return fmt.Errorf("update failed output: %w", err)
		}

		updated, err := result.RowsAffected()
		if err != nil || updated > 0 {
			return err
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM output_items WHERE tracked_item_id = ?`, trackedID); err != nil {
		return fmt.Errorf("delete old output: %w", err)
	}

	_, err := tx.ExecContext(ctx, `INSERT INTO output_items
		(id, tracked_item_id, status, item_json, error, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		p.NewID(), trackedID, res.Status, content, message, now, now)

	return err
}
