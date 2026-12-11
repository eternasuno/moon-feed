package runner

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// TrialRequest contains the draft and feeds selected in the editor.
type TrialRequest struct {
	ScriptID, Code        string
	FeedIDs               []string
	TimeoutSec, MemoryMiB *int
}

// TrialResult contains the preview or a script failure, along with logs and timing.
type TrialResult struct {
	OK        bool
	Error     string
	Logs      []string
	Feed      *rss.Channel
	XML       string
	ElapsedMS int64
}

// Trial runs a draft under the shared gate without publishing or updating the cache.
func (r *Runner) Trial(ctx context.Context, req TrialRequest) (TrialResult, error) {
	if err := validateTrialLimits(req); err != nil {
		return TrialResult{}, err
	}

	if err := r.Gate.Acquire(ctx); err != nil {
		return TrialResult{}, err
	}
	defer r.Gate.Release()

	started := r.Clock.Now()
	cfg := r.Settings.Get()
	limits := trialLimits(req, cfg)
	feeds, err := r.trialFeeds(ctx, req.FeedIDs, cfg.DefaultMaxItems)
	if err != nil {
		return TrialResult{}, err
	}

	host := scriptHost{
		runner: r, claim: Claim{ScriptID: req.ScriptID, Code: req.Code, Feeds: feeds, Limits: limits},
		memo: make(map[string][]byte), logs: []string{},
	}
	result := r.execute(ctx, &host, cfg, true)
	if host.dbErr != nil {
		return TrialResult{}, host.dbErr
	}

	if err := ctx.Err(); err != nil {
		return TrialResult{}, err
	}

	return TrialResult{
		OK: result.Err == nil, Error: errorMessage(result.Err), Logs: host.logs,
		Feed: result.Feed, XML: string(result.XML), ElapsedMS: r.Clock.Now().Sub(started).Milliseconds(),
	}, nil
}

func (r *Runner) trialFeeds(ctx context.Context, ids []string, defaultMaxItems int) ([]model.Feed, error) {
	var feeds []model.Feed
	encoded, _ := json.Marshal(ids)
	err := r.DB.ReadTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, name, url, coalesce(max_items, ?) FROM feeds
			WHERE id IN (SELECT value FROM json_each(?)) ORDER BY created_at, id`,
			defaultMaxItems, string(encoded))
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()

		feeds, err = readTrialFeeds(rows, ids)

		return err
	})

	return feeds, err
}

func readTrialFeeds(rows *sql.Rows, ids []string) ([]model.Feed, error) {
	var feeds []model.Feed
	found := make(map[string]struct{}, len(ids))
	for rows.Next() {
		var feed model.Feed
		if err := rows.Scan(&feed.ID, &feed.Name, &feed.URL, &feed.MaxItems); err != nil {
			return nil, err
		}

		feeds = append(feeds, feed)
		found[feed.ID] = struct{}{}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, id := range ids {
		if _, ok := found[id]; !ok {
			return nil, apperr.Validation("feed_ids", fmt.Sprintf("unknown feed %q", id))
		}
	}

	return feeds, nil
}

func validateTrialLimits(req TrialRequest) error {
	if err := validateTrialLimit("timeout_sec", "seconds", req.TimeoutSec, settings.MinTimeoutSec, settings.MaxTimeoutSec); err != nil {
		return err
	}

	return validateTrialLimit("memory_mib", "MiB", req.MemoryMiB, settings.MinMemoryMiB, settings.MaxMemoryMiB)
}

func validateTrialLimit(field, unit string, value *int, minValue, maxValue int) error {
	if value == nil {
		return nil
	}

	if *value < minValue {
		return apperr.Validation(field, fmt.Sprintf("must be at least %d %s", minValue, unit))
	}

	if *value > maxValue {
		return apperr.Validation(field, fmt.Sprintf("must be at most %d %s", maxValue, unit))
	}

	return nil
}

func trialLimits(req TrialRequest, cfg settings.Settings) Limits {
	timeout := cfg.DefaultTimeoutSec
	if req.TimeoutSec != nil {
		timeout = *req.TimeoutSec
	}

	memory := cfg.DefaultMemoryMiB
	if req.MemoryMiB != nil {
		memory = *req.MemoryMiB
	}

	return Limits{Timeout: time.Duration(timeout) * time.Second, MemoryBytes: uint64(settings.MiB(memory))}
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	const maxErrorBytes = 4 << 10
	message := err.Error()

	return strings.ToValidUTF8(message[:min(len(message), maxErrorBytes)], "")
}
