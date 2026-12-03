package scheduler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func (s *Scheduler) dueScripts(ctx context.Context) ([]string, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT script_id FROM jobs WHERE next_run_at <= ? ORDER BY next_run_at, script_id`,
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
		claim := runner.Claim{ScriptID: id, RunID: s.Runner.NewID(), StartedAt: now}
		err := tx.QueryRowContext(ctx, `UPDATE jobs SET state = 'running', run_id = ?, started_at = ?, next_run_at = NULL
			WHERE script_id = ? AND state = 'idle' AND next_run_at IS NOT NULL AND next_run_at <= ?
			AND EXISTS (SELECT 1 FROM scripts WHERE id = jobs.script_id AND status = 'active')
			RETURNING run_id`, claim.RunID, now, id, now).Scan(&claim.RunID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return err
		}

		if err := s.readClaim(ctx, tx, &claim); err != nil {
			return err
		}

		claimed = &claim

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("claim script %s: %w", id, err)
	}

	return claimed, nil
}

func (s *Scheduler) readClaim(ctx context.Context, tx *sql.Tx, claim *runner.Claim) error {
	cfg := s.Runner.Settings.Get()
	var timeoutSec, memoryMiB, cacheMiB int
	err := tx.QueryRowContext(ctx, `SELECT code, coalesce(timeout_sec, ?), coalesce(memory_mib, ?), coalesce(cache_mib, ?)
		FROM scripts WHERE id = ?`, cfg.DefaultTimeoutSec, cfg.DefaultMemoryMiB, cfg.DefaultCacheMiB, claim.ScriptID).
		Scan(&claim.Code, &timeoutSec, &memoryMiB, &cacheMiB)
	if err != nil {
		return err
	}

	claim.Limits = runner.Limits{
		Timeout: time.Duration(timeoutSec) * time.Second, MemoryBytes: uint64(settings.MiB(memoryMiB)), CacheBytes: settings.MiB(cacheMiB),
	}
	claim.Feeds, err = selectedFeeds(ctx, tx, claim.ScriptID, cfg.DefaultMaxItems)

	return err
}

func selectedFeeds(ctx context.Context, tx *sql.Tx, id string, defaultMaxItems int) ([]model.Feed, error) {
	rows, err := tx.QueryContext(ctx, `SELECT feed.id, feed.name, feed.url, coalesce(feed.max_items, ?) FROM feeds AS feed
		JOIN script_feeds AS selected ON selected.feed_id = feed.id
		WHERE selected.script_id = ? ORDER BY feed.created_at, feed.id`, defaultMaxItems, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var feeds []model.Feed
	for rows.Next() {
		var feed model.Feed
		if err := rows.Scan(&feed.ID, &feed.Name, &feed.URL, &feed.MaxItems); err != nil {
			return nil, err
		}

		feeds = append(feeds, feed)
	}

	return feeds, rows.Err()
}
