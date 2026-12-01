package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/source"
)

// Claim holds a job and the script and feed metadata captured when it was claimed.
type Claim struct {
	JobID, TrackedItemID, FeedID string
	Request                      sandbox.Request
}

// Claim atomically takes the oldest unclaimed job, or returns nil for an empty queue.
func (p *Pool) Claim(ctx context.Context) (*Claim, error) {
	var claimed *Claim
	err := p.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		var claim Claim
		var input string
		err := tx.QueryRowContext(ctx, `
			UPDATE jobs SET claimed_at = ?
			WHERE id = (SELECT id FROM jobs WHERE claimed_at IS NULL ORDER BY id LIMIT 1)
			RETURNING id, tracked_item_id, input_json`, clock.Millis(p.Clock.Now())).
			Scan(&claim.JobID, &claim.TrackedItemID, &input)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return err
		}

		if err := json.Unmarshal([]byte(input), &claim.Request.Item); err != nil {
			return fmt.Errorf("decode job input: %w", err)
		}

		if claim.Request.Item.Categories == nil {
			claim.Request.Item.Categories = []string{}
		}

		claimed = &claim

		return readClaimFeed(ctx, tx, &claim)
	})
	if err != nil {
		return nil, fmt.Errorf("claim job: %w", err)
	}

	return claimed, nil
}

func readClaimFeed(ctx context.Context, tx *sql.Tx, claim *Claim) error {
	var channelJSON string
	var src source.Source
	feed := &claim.Request.Feed
	err := tx.QueryRowContext(ctx, `
		SELECT f.id, f.name, f.channel_json, s.kind, s.value, COALESCE(p.code, '')
		FROM tracked_items AS t
		JOIN feeds AS f ON f.id = t.feed_id
		JOIN feed_sources AS s ON s.feed_id = f.id
		LEFT JOIN feed_processors AS p ON p.feed_id = f.id
		WHERE t.id = ?`, claim.TrackedItemID).
		Scan(&claim.FeedID, &feed.Name, &channelJSON, &src.Kind, &src.Value, &claim.Request.Code)
	if err != nil {
		return fmt.Errorf("read job feed: %w", err)
	}

	var channel source.Channel
	if err := json.Unmarshal([]byte(channelJSON), &channel); err != nil {
		return fmt.Errorf("decode feed channel: %w", err)
	}

	feed.Title, feed.Link = channel.Title, channel.Link
	if src.Kind == source.KindRSSURL {
		feed.URL = src.Value
	}

	return nil
}
