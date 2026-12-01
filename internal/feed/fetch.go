package feed

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
)

func (r *Repo) DueFeeds(ctx context.Context, limit int) ([]Due, error) {
	rows, err := r.DB.Read.QueryContext(ctx, `SELECT st.feed_id, s.kind, s.value
		FROM feed_state AS st JOIN feed_sources AS s ON s.feed_id = st.feed_id
		WHERE st.next_fetch_at <= ? ORDER BY st.next_fetch_at LIMIT ?`, clock.Millis(r.Clock.Now()), limit)
	if err != nil {
		return nil, fmt.Errorf("list due feeds: %w", err)
	}
	defer func() { _ = rows.Close() }()

	due := []Due{}
	for rows.Next() {
		var feed Due
		if err := rows.Scan(&feed.FeedID, &feed.Source.Kind, &feed.Source.Value); err != nil {
			return nil, fmt.Errorf("read due feed: %w", err)
		}

		due = append(due, feed)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate due feeds: %w", err)
	}

	return due, nil
}

func (r *Repo) NextFetchAt(ctx context.Context) (time.Time, bool, error) {
	var next sql.NullInt64
	if err := r.DB.Read.QueryRowContext(ctx, `SELECT MIN(next_fetch_at) FROM feed_state`).Scan(&next); err != nil {
		return time.Time{}, false, fmt.Errorf("read next fetch time: %w", err)
	}

	if !next.Valid {
		return time.Time{}, false, nil
	}

	return time.UnixMilli(next.Int64).UTC(), true, nil
}

func (r *Repo) ApplySuccess(ctx context.Context, feedID string, src source.Source, entries []source.Entry, g settings.Global) (int, error) {
	var dispatched int
	err := r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		opts, current, err := currentFetchOptions(ctx, tx, feedID, src)
		if err != nil || !current {
			return err
		}

		now := r.Clock.Now()
		tracked := Track(entries, EffectiveRetention(opts, g))
		if err := pruneTrackedItems(ctx, tx, feedID, tracked); err != nil {
			return err
		}

		dispatched, err = r.trackAndDispatch(ctx, tx, feedID, tracked, clock.Millis(now))
		if err != nil {
			return err
		}

		next := r.nextFetch(now, EffectiveInterval(opts, g))
		_, err = tx.ExecContext(ctx, `UPDATE feed_state SET last_fetch_at = ?, last_success_at = ?,
			last_error = NULL, next_fetch_at = ? WHERE feed_id = ?`, clock.Millis(now), clock.Millis(now), clock.Millis(next), feedID)
		if err != nil {
			return fmt.Errorf("record successful fetch: %w", err)
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return dispatched, nil
}

func (r *Repo) ApplyFailure(ctx context.Context, feedID string, src source.Source, fetchErr string, g settings.Global) error {
	return r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		opts, current, err := currentFetchOptions(ctx, tx, feedID, src)
		if err != nil || !current {
			return err
		}

		now := r.Clock.Now()
		next := r.nextFetch(now, EffectiveInterval(opts, g))
		_, err = tx.ExecContext(ctx, `UPDATE feed_state SET last_fetch_at = ?, last_error = ?, next_fetch_at = ?
			WHERE feed_id = ?`, clock.Millis(now), fetchErr, clock.Millis(next), feedID)
		if err != nil {
			return fmt.Errorf("record failed fetch: %w", err)
		}

		return nil
	})
}

func currentFetchOptions(ctx context.Context, tx *sql.Tx, feedID string, src source.Source) (Options, bool, error) {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT f.options_json FROM feeds AS f
		JOIN feed_sources AS s ON s.feed_id = f.id WHERE f.id = ? AND s.kind = ? AND s.value = ?`,
		feedID, src.Kind, src.Value).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Options{}, false, nil
	}

	if err != nil {
		return Options{}, false, fmt.Errorf("read current fetch options: %w", err)
	}

	var opts Options
	if err := json.Unmarshal([]byte(raw), &opts); err != nil {
		return Options{}, false, fmt.Errorf("decode current fetch options: %w", err)
	}

	return opts, true, nil
}

func pruneTrackedItems(ctx context.Context, tx *sql.Tx, feedID string, tracked []Tracked) error {
	keep := make(map[string]struct{}, len(tracked))
	for _, entry := range tracked {
		keep[entry.Key] = struct{}{}
	}

	ids, err := obsoleteTrackedIDs(ctx, tx, feedID, keep)
	if err != nil {
		return err
	}

	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tracked_items WHERE id = ?`, id); err != nil {
			return fmt.Errorf("delete obsolete tracked item: %w", err)
		}
	}

	return nil
}

func obsoleteTrackedIDs(ctx context.Context, tx *sql.Tx, feedID string, keep map[string]struct{}) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, dedup_key FROM tracked_items WHERE feed_id = ?`, feedID)
	if err != nil {
		return nil, fmt.Errorf("read existing tracked items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ids []string
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, fmt.Errorf("read existing tracked item: %w", err)
		}

		if _, retained := keep[key]; !retained {
			ids = append(ids, id)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate existing tracked items: %w", err)
	}

	return ids, nil
}

func (r *Repo) trackAndDispatch(ctx context.Context, tx *sql.Tx, feedID string, tracked []Tracked, now int64) (int, error) {
	var dispatched int
	for position, entry := range tracked {
		var id string
		err := tx.QueryRowContext(ctx, `INSERT INTO tracked_items (id, feed_id, dedup_key, position) VALUES (?, ?, ?, ?)
			ON CONFLICT(feed_id, dedup_key) DO UPDATE SET position = excluded.position RETURNING id`,
			r.NewID(), feedID, entry.Key, position).Scan(&id)
		if err != nil {
			return 0, fmt.Errorf("upsert tracked item: %w", err)
		}

		created, err := r.dispatchFetchJob(ctx, tx, id, entry.Entry.Item, now)
		if err != nil {
			return 0, err
		}

		if created {
			dispatched++
		}
	}

	return dispatched, nil
}

func (r *Repo) dispatchFetchJob(ctx context.Context, tx *sql.Tx, trackedID string, input item.Item, now int64) (bool, error) {
	var eligible bool
	err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM jobs WHERE tracked_item_id = ?)
		AND NOT EXISTS (SELECT 1 FROM output_items WHERE tracked_item_id = ? AND status <> ?)`,
		trackedID, trackedID, item.StatusFailed).Scan(&eligible)
	if err != nil {
		return false, fmt.Errorf("check fetch job eligibility: %w", err)
	}

	if !eligible {
		return false, nil
	}

	if input.Categories == nil {
		input.Categories = []string{}
	}

	raw, err := json.Marshal(input)
	if err != nil {
		return false, fmt.Errorf("encode fetch job input: %w", err)
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO jobs (id, tracked_item_id, input_json, created_at, claimed_at)
		VALUES (?, ?, ?, ?, NULL)`, r.NewID(), trackedID, string(raw), now)
	if err != nil {
		return false, fmt.Errorf("insert fetch job: %w", err)
	}

	return true, nil
}
