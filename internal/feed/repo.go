package feed

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/settings"
)

const feedView = `
	SELECT f.id, f.name, f.channel_json, f.options_json, f.created_at, f.updated_at,
	       s.kind, s.value, st.next_fetch_at, st.last_fetch_at, st.last_success_at, st.last_error,
	       EXISTS (SELECT 1 FROM tracked_items AS t
	               JOIN output_items AS o ON o.tracked_item_id = t.id
	               WHERE t.feed_id = f.id AND o.status = ?),
	       (SELECT COUNT(*) FROM tracked_items AS t
	        JOIN jobs AS j ON j.tracked_item_id = t.id WHERE t.feed_id = f.id)
	FROM feeds AS f
	JOIN feed_sources AS s ON s.feed_id = f.id
	JOIN feed_state AS st ON st.feed_id = f.id`

func (r *Repo) Create(ctx context.Context, in Input) (Feed, error) {
	channel, err := json.Marshal(in.Channel)
	if err != nil {
		return Feed{}, fmt.Errorf("encode feed channel: %w", err)
	}

	options, err := json.Marshal(in.Options)
	if err != nil {
		return Feed{}, fmt.Errorf("encode feed options: %w", err)
	}

	var created Feed
	err = r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		now := clock.Millis(r.Clock.Now())
		id := r.NewID()
		_, err := tx.ExecContext(ctx, `INSERT INTO feeds (id, name, channel_json, options_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, id, strings.TrimSpace(in.Name), string(channel), string(options), now, now)
		if err != nil {
			return fmt.Errorf("insert feed: %w", err)
		}

		_, err = tx.ExecContext(ctx, `INSERT INTO feed_sources (id, feed_id, kind, value, updated_at)
			VALUES (?, ?, ?, ?, ?)`, r.NewID(), id, in.Source.Kind, in.Source.Value, now)
		if err != nil {
			return fmt.Errorf("insert feed source: %w", err)
		}

		_, err = tx.ExecContext(ctx, `INSERT INTO feed_state (id, feed_id, next_fetch_at)
			VALUES (?, ?, ?)`, r.NewID(), id, now)
		if err != nil {
			return fmt.Errorf("insert feed state: %w", err)
		}

		created, err = readFeed(ctx, tx, id)

		return err
	})

	return created, err
}

func (r *Repo) Get(ctx context.Context, id string) (Feed, error) {
	return readFeed(ctx, r.DB.Read, id)
}

type feedQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func readFeed(ctx context.Context, db feedQuerier, id string) (Feed, error) {
	return scanFeed(db.QueryRowContext(ctx, feedView+` WHERE f.id = ?`, item.StatusFailed, id))
}

func (r *Repo) List(ctx context.Context) ([]Feed, error) {
	rows, err := r.DB.Read.QueryContext(ctx, feedView+` ORDER BY f.created_at, f.id`, item.StatusFailed)
	if err != nil {
		return nil, fmt.Errorf("list feeds: %w", err)
	}
	defer func() { _ = rows.Close() }()

	feeds := []Feed{}
	for rows.Next() {
		f, err := scanFeed(rows)
		if err != nil {
			return nil, err
		}

		feeds = append(feeds, f)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate feeds: %w", err)
	}

	return feeds, nil
}

type feedScanner interface {
	Scan(...any) error
}

func scanFeed(row feedScanner) (Feed, error) {
	var f Feed
	var channel, options string
	err := row.Scan(&f.ID, &f.Name, &channel, &options, &f.CreatedAt, &f.UpdatedAt,
		&f.Source.Kind, &f.Source.Value, &f.State.NextFetchAt, &f.State.LastFetchAt,
		&f.State.LastSuccessAt, &f.State.LastError, &f.HasFailed, &f.Processing)
	if err != nil {
		return Feed{}, feedRowError("read feed", err)
	}

	if err := json.Unmarshal([]byte(channel), &f.Channel); err != nil {
		return Feed{}, fmt.Errorf("decode feed channel: %w", err)
	}

	if err := json.Unmarshal([]byte(options), &f.Options); err != nil {
		return Feed{}, fmt.Errorf("decode feed options: %w", err)
	}

	return f, nil
}

func (r *Repo) Update(ctx context.Context, id string, in Input, g settings.Global) (Feed, error) {
	in.Name = strings.TrimSpace(in.Name)
	var updated Feed
	err := r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		current, err := readFeed(ctx, tx, id)
		if err != nil {
			return err
		}

		now := clock.Millis(r.Clock.Now())
		if err := updateFeedConfig(ctx, tx, current, in, now); err != nil {
			return err
		}

		next := nextFetchAfterEdit(current, in, g, now)
		if next != current.State.NextFetchAt {
			_, err := tx.ExecContext(ctx, `UPDATE feed_state SET next_fetch_at = ? WHERE feed_id = ?`, next, id)
			if err != nil {
				return fmt.Errorf("reschedule feed: %w", err)
			}
		}

		current.Input = in
		current.UpdatedAt = now
		current.State.NextFetchAt = next
		updated = current

		return nil
	})

	return updated, err
}

func updateFeedConfig(ctx context.Context, tx *sql.Tx, current Feed, in Input, now int64) error {
	options, err := json.Marshal(in.Options)
	if err != nil {
		return fmt.Errorf("encode feed options: %w", err)
	}

	_, err = tx.ExecContext(ctx, `UPDATE feeds SET name = ?, options_json = ?, updated_at = ? WHERE id = ?`,
		in.Name, string(options), now, current.ID)
	if err != nil {
		return fmt.Errorf("update feed: %w", err)
	}

	if in.Channel != current.Channel {
		channel, err := json.Marshal(in.Channel)
		if err != nil {
			return fmt.Errorf("encode feed channel: %w", err)
		}

		_, err = tx.ExecContext(ctx, `UPDATE feeds SET channel_json = ? WHERE id = ?`, string(channel), current.ID)
		if err != nil {
			return fmt.Errorf("update feed channel: %w", err)
		}
	}

	if in.Source != current.Source {
		_, err := tx.ExecContext(ctx, `UPDATE feed_sources SET kind = ?, value = ?, updated_at = ?
			WHERE feed_id = ?`, in.Source.Kind, in.Source.Value, now, current.ID)
		if err != nil {
			return fmt.Errorf("update feed source: %w", err)
		}
	}

	return nil
}

func nextFetchAfterEdit(current Feed, in Input, g settings.Global, now int64) int64 {
	if in.Source != current.Source {
		return now
	}

	interval := EffectiveInterval(in.Options, g)
	if current.State.LastFetchAt == nil || interval == EffectiveInterval(current.Options, g) {
		return current.State.NextFetchAt
	}

	lastFetch := time.UnixMilli(*current.State.LastFetchAt)

	return max(now, clock.Millis(lastFetch.Add(interval)))
}

func (r *Repo) Delete(ctx context.Context, id string) error {
	return r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `DELETE FROM feeds WHERE id = ?`, id)
		if err != nil {
			return fmt.Errorf("delete feed: %w", err)
		}

		count, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("count deleted feeds: %w", err)
		}

		if count == 0 {
			return apperr.ErrNotFound
		}

		return nil
	})
}

func (r *Repo) Items(ctx context.Context, id string) ([]TrackedItem, error) {
	var items []TrackedItem
	err := r.DB.ReadTx(ctx, func(tx *sql.Tx) error {
		if err := requireFeed(ctx, tx, id); err != nil {
			return err
		}

		var err error
		items, err = readTrackedItems(ctx, tx, id)

		return err
	})

	return items, err
}

func readTrackedItems(ctx context.Context, tx *sql.Tx, id string) ([]TrackedItem, error) {
	rows, err := tx.QueryContext(ctx, `SELECT t.id, t.position, j.id IS NOT NULL,
		o.id, o.status, o.item_json, o.error, o.created_at, o.updated_at
		FROM tracked_items AS t
		LEFT JOIN jobs AS j ON j.tracked_item_id = t.id
		LEFT JOIN output_items AS o ON o.tracked_item_id = t.id
		WHERE t.feed_id = ? ORDER BY t.position`, id)
	if err != nil {
		return nil, fmt.Errorf("list tracked items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := []TrackedItem{}
	for rows.Next() {
		tracked, err := scanTrackedItem(rows)
		if err != nil {
			return nil, err
		}

		items = append(items, tracked)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tracked items: %w", err)
	}

	return items, nil
}

func scanTrackedItem(row *sql.Rows) (TrackedItem, error) {
	var tracked TrackedItem
	var id, status, content sql.NullString
	var created, updated sql.NullInt64
	var output Output
	err := row.Scan(&tracked.ID, &tracked.Position, &tracked.Processing,
		&id, &status, &content, &output.Error, &created, &updated)
	if err != nil {
		return TrackedItem{}, fmt.Errorf("read tracked item: %w", err)
	}

	if id.Valid {
		output.ID = id.String
		output.Status = item.Status(status.String)
		output.CreatedAt = created.Int64
		output.UpdatedAt = updated.Int64
		if err := json.Unmarshal([]byte(content.String), &output.Item); err != nil {
			return TrackedItem{}, fmt.Errorf("decode output item: %w", err)
		}

		tracked.Output = &output
	}

	return tracked, nil
}

func (r *Repo) Processor(ctx context.Context, id string) (string, error) {
	var code sql.NullString
	err := r.DB.Read.QueryRowContext(ctx, `SELECT p.code FROM feeds AS f
		LEFT JOIN feed_processors AS p ON p.feed_id = f.id WHERE f.id = ?`, id).Scan(&code)
	if err != nil {
		return "", feedRowError("read feed processor", err)
	}

	return code.String, nil
}

func (r *Repo) SaveProcessor(ctx context.Context, id, code string) error {
	return r.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		if err := requireFeed(ctx, tx, id); err != nil {
			return err
		}

		if code == "" {
			_, err := tx.ExecContext(ctx, `DELETE FROM feed_processors WHERE feed_id = ?`, id)
			if err != nil {
				return fmt.Errorf("delete feed processor: %w", err)
			}

			return nil
		}

		return r.upsertProcessor(ctx, tx, id, code)
	})
}

func (r *Repo) upsertProcessor(ctx context.Context, tx *sql.Tx, id, code string) error {
	var processorID string
	err := tx.QueryRowContext(ctx, `SELECT id FROM feed_processors WHERE feed_id = ?`, id).Scan(&processorID)
	if errors.Is(err, sql.ErrNoRows) {
		processorID = r.NewID()
	} else if err != nil {
		return fmt.Errorf("read feed processor ID: %w", err)
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO feed_processors (id, feed_id, code, updated_at)
		VALUES (?, ?, ?, ?) ON CONFLICT (feed_id) DO UPDATE SET code = excluded.code, updated_at = excluded.updated_at`,
		processorID, id, code, clock.Millis(r.Clock.Now()))
	if err != nil {
		return fmt.Errorf("save feed processor: %w", err)
	}

	return nil
}

func requireFeed(ctx context.Context, tx *sql.Tx, id string) error {
	var found string
	err := tx.QueryRowContext(ctx, `SELECT id FROM feeds WHERE id = ?`, id).Scan(&found)
	if err != nil {
		return feedRowError("check feed exists", err)
	}

	return nil
}

func feedRowError(operation string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.ErrNotFound
	}

	return fmt.Errorf("%s: %w", operation, err)
}
