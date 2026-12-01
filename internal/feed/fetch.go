package feed

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
)

const dueFeedSelect = `SELECT st.feed_id, s.kind, s.value, st.next_fetch_at
	FROM feed_state AS st JOIN feed_sources AS s ON s.feed_id = st.feed_id`

const skipFetchFeeds = `NOT EXISTS (SELECT 1 FROM json_each(?) WHERE value = st.feed_id)`

func (r *Repo) DueFeeds(ctx context.Context, limit int, skipped ...string) ([]string, error) {
	skipJSON, err := json.Marshal(skipped)
	if err != nil {
		return nil, fmt.Errorf("encode skipped feeds: %w", err)
	}

	rows, err := r.DB.Read.QueryContext(ctx, `SELECT st.feed_id FROM feed_state AS st
		WHERE st.next_fetch_at <= ? AND `+skipFetchFeeds+`
		ORDER BY st.next_fetch_at LIMIT ?`, r.Clock.Now().UnixMilli(), string(skipJSON), limit)
	if err != nil {
		return nil, fmt.Errorf("list due feeds: %w", err)
	}
	defer func() { _ = rows.Close() }()

	due := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read due feed: %w", err)
		}

		due = append(due, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate due feeds: %w", err)
	}

	return due, nil
}

// DueFeed returns the current fetch target if the feed still exists and is due.
func (r *Repo) DueFeed(ctx context.Context, feedID string) (Due, bool, error) {
	var f Due
	err := r.DB.Read.QueryRowContext(ctx, dueFeedSelect+`
		WHERE st.feed_id = ? AND st.next_fetch_at <= ?`, feedID, r.Clock.Now().UnixMilli()).
		Scan(&f.FeedID, &f.Source.Kind, &f.Source.Value, &f.NextFetchAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Due{}, false, nil
	}

	if err != nil {
		return Due{}, false, fmt.Errorf("read current due feed: %w", err)
	}

	return f, true, nil
}

func (r *Repo) NextFetchAt(ctx context.Context, skipped ...string) (time.Time, bool, error) {
	skipJSON, err := json.Marshal(skipped)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("encode skipped feeds: %w", err)
	}

	var next sql.NullInt64
	if err := r.DB.Read.QueryRowContext(ctx, `SELECT MIN(next_fetch_at) FROM feed_state AS st
		WHERE `+skipFetchFeeds, string(skipJSON)).Scan(&next); err != nil {
		return time.Time{}, false, fmt.Errorf("read next fetch time: %w", err)
	}

	if !next.Valid {
		return time.Time{}, false, nil
	}

	return time.UnixMilli(next.Int64).UTC(), true, nil
}

// ApplyDueSuccess reconciles items only if the source and deadline still match the fetch target.
func (r *Repo) ApplyDueSuccess(ctx context.Context, f Due, entries []source.Entry) (int, error) {
	var dispatched int
	err := r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		opts, g, current, err := currentFetchPolicy(ctx, tx, f)
		if err != nil || !current {
			return err
		}

		now := r.Clock.Now()
		tracked := Track(entries, EffectiveRetention(opts, g))
		if err := pruneTrackedItems(ctx, tx, f.FeedID, tracked); err != nil {
			return err
		}

		dispatched, err = r.trackAndDispatch(ctx, tx, f.FeedID, tracked, now.UnixMilli())
		if err != nil {
			return err
		}

		next := r.nextFetch(now, EffectiveInterval(opts, g))
		_, err = tx.ExecContext(ctx, `UPDATE feed_state SET last_fetch_at = ?, last_success_at = ?,
			last_error = NULL, next_fetch_at = ? WHERE feed_id = ?`, now.UnixMilli(), now.UnixMilli(), next.UnixMilli(), f.FeedID)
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

// ApplyDueFailure records the upstream error only if the source and deadline still match the fetch target.
func (r *Repo) ApplyDueFailure(ctx context.Context, f Due, fetchErr string) error {
	return r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		opts, g, current, err := currentFetchPolicy(ctx, tx, f)
		if err != nil || !current {
			return err
		}

		now := r.Clock.Now()
		next := r.nextFetch(now, EffectiveInterval(opts, g))
		_, err = tx.ExecContext(ctx, `UPDATE feed_state SET last_fetch_at = ?, last_error = ?, next_fetch_at = ?
			WHERE feed_id = ?`, now.UnixMilli(), fetchErr, next.UnixMilli(), f.FeedID)
		if err != nil {
			return fmt.Errorf("record failed fetch: %w", err)
		}

		return nil
	})
}

func currentFetchPolicy(ctx context.Context, tx *sql.Tx, f Due) (Options, settings.Global, bool, error) {
	var rawOptions string
	var rawSettings string
	err := tx.QueryRowContext(ctx, `SELECT f.options_json, (SELECT value_json FROM settings) FROM feeds AS f
		JOIN feed_sources AS s ON s.feed_id = f.id JOIN feed_state AS st ON st.feed_id = f.id
		WHERE f.id = ? AND s.kind = ? AND s.value = ? AND st.next_fetch_at = ?`,
		f.FeedID, f.Source.Kind, f.Source.Value, f.NextFetchAt).Scan(&rawOptions, &rawSettings)
	if errors.Is(err, sql.ErrNoRows) {
		return Options{}, settings.Global{}, false, nil
	}

	if err != nil {
		return Options{}, settings.Global{}, false, fmt.Errorf("read current fetch policy: %w", err)
	}

	var opts Options
	if err := json.Unmarshal([]byte(rawOptions), &opts); err != nil {
		return Options{}, settings.Global{}, false, fmt.Errorf("decode current fetch options: %w", err)
	}

	current := settings.Defaults("")
	if err := json.Unmarshal([]byte(rawSettings), &current); err != nil {
		return Options{}, settings.Global{}, false, fmt.Errorf("decode fetch settings: %w", err)
	}

	return opts, current.Global, true, nil
}

func pruneTrackedItems(ctx context.Context, tx *sql.Tx, feedID string, tracked []Tracked) error {
	keys := make([]string, 0, len(tracked))
	for _, entry := range tracked {
		keys = append(keys, entry.Key)
	}

	retained, err := json.Marshal(keys)
	if err != nil {
		return fmt.Errorf("encode retained dedup keys: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM tracked_items WHERE feed_id = ?
		AND dedup_key NOT IN (SELECT value FROM json_each(?))`, feedID, string(retained)); err != nil {
		return fmt.Errorf("delete obsolete tracked items: %w", err)
	}

	return nil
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
