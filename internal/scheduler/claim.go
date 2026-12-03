package scheduler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/runner"
)

func (s *Scheduler) dueScripts(ctx context.Context) ([]string, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id FROM scripts WHERE next_run_at <= ? ORDER BY next_run_at, id`,
		s.Clock.Now().UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("list due scripts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var due []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read due script id: %w", err)
		}

		due = append(due, id)
	}

	return due, rows.Err()
}

func (s *Scheduler) claim(ctx context.Context, id string) (*runner.Claim, error) {
	var claimed *runner.Claim
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		now := s.Clock.Now().UnixMilli()
		claim := runner.Claim{ScriptID: id, StartedAt: now}
		err := tx.QueryRowContext(ctx, `UPDATE scripts SET next_run_at = NULL, last_started_at = ?
			WHERE id = ? AND next_run_at <= ? RETURNING code`, now, id, now).Scan(&claim.Code)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return err
		}

		claim.Subscriptions, err = selectedSubscriptions(ctx, tx, id, s.Runner.Settings.Get().DefaultMaxItems)
		if err != nil {
			return err
		}

		claim.RunID = s.Runner.NewID()
		claimed = &claim

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("claim script %s: %w", id, err)
	}

	return claimed, nil
}

func selectedSubscriptions(ctx context.Context, tx *sql.Tx, id string, defaultMaxItems int) ([]model.Subscription, error) {
	rows, err := tx.QueryContext(ctx, `SELECT sub.id, sub.name, sub.url, coalesce(sub.max_items, ?) FROM subscriptions AS sub
		JOIN script_subscriptions AS selected ON selected.subscription_id = sub.id
		WHERE selected.script_id = ? ORDER BY sub.created_at, sub.id`, defaultMaxItems, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var subscriptions []model.Subscription
	for rows.Next() {
		var sub model.Subscription
		if err := rows.Scan(&sub.ID, &sub.Name, &sub.URL, &sub.MaxItems); err != nil {
			return nil, err
		}

		subscriptions = append(subscriptions, sub)
	}

	return subscriptions, rows.Err()
}
