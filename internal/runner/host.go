package runner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
	"golang.org/x/sync/errgroup"
)

type scriptHost struct {
	runner  *Runner
	claim   Claim
	secrets settings.Settings
	touched map[string]struct{}
	memo    map[string][]byte
	logs    []string
	dbErr   error
}

func (h *scriptHost) Feeds(ctx context.Context) ([]model.FeedData, error) {
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(4)
	feeds := make([]model.FeedData, len(h.claim.Feeds))
	var decodedBytes atomic.Uint64
	for i, config := range h.claim.Feeds {
		if ctx.Err() != nil {
			break
		}

		group.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}

			return h.fetchFeed(ctx, config, &feeds[i], &decodedBytes)
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	return feeds, nil
}

func (h *scriptHost) fetchFeed(ctx context.Context, config model.Feed, dest *model.FeedData, decodedBytes *atomic.Uint64) error {
	feed, err := h.runner.Fetcher.Fetch(ctx, config)
	if err != nil {
		return err
	}

	limit := h.claim.Limits.MemoryBytes
	if decodedBytes.Add(feedTextBytes(feed)) > limit {
		return fmt.Errorf("feed data exceeds the memory limit (%d MiB)", limit/uint64(settings.MiB(1)))
	}

	*dest = feed

	return nil
}

func feedTextBytes(feed model.FeedData) uint64 {
	size := uint64(len(feed.ID)) + uint64(len(feed.URL)) + optionalTextBytes(feed.Title, feed.Link, feed.Description)
	for _, item := range feed.Items {
		size += uint64(len(item.ID)) + optionalTextBytes(item.Title, item.Link, item.Description, item.Content)
	}

	return size
}

func optionalTextBytes(fields ...*string) uint64 {
	var size uint64
	for _, field := range fields {
		if field != nil {
			size += uint64(len(*field))
		}
	}

	return size
}

func (h *scriptHost) Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error) {
	return h.runner.Web.Fetch(ctx, req)
}

// LLM enforces the daily quota and records every dispatched call.
func (h *scriptHost) LLM(ctx context.Context, req model.LLMRequest) (string, error) {
	exceeded, err := h.runner.LLMCalls.Exceeded(ctx)
	if err != nil {
		h.recordDBError(ctx, err)

		return "", err
	}

	if exceeded {
		return "", errors.New("daily token limit exceeded")
	}

	reply, usage, err := h.runner.LLM.Chat(ctx, req)
	if usage.Model == "" {
		return reply, err
	}

	if recordErr := h.runner.LLMCalls.Record(context.WithoutCancel(ctx), h.claim.ScriptID, usage, err); recordErr != nil {
		h.dbErr = recordErr

		return "", recordErr
	}

	return reply, err
}

func (h *scriptHost) CacheGet(ctx context.Context, key string) ([]byte, bool, error) {
	if data, found := h.memo[key]; found {
		return data, true, nil
	}

	if h.claim.ScriptID == "" {
		return nil, false, nil
	}

	limit := h.claim.Limits.MemoryBytes
	data, found, err := h.runner.Cache.LookupWithinLimit(ctx, h.claim.ScriptID, key, limit)
	if errors.Is(err, cache.ErrEntryTooLarge) {
		return nil, false, fmt.Errorf("cache entry for key exceeds the memory limit (%d MiB)", limit/uint64(settings.MiB(1)))
	}

	if err != nil {
		h.recordDBError(ctx, err)
	}

	if found && h.touched != nil {
		h.touched[key] = struct{}{}
	}

	return data, found, err
}

func (h *scriptHost) CachePut(ctx context.Context, key string, data []byte) (bool, error) {
	if h.memo != nil {
		h.memo[key] = data

		return true, nil
	}

	stored, err := h.runner.Cache.Insert(ctx, h.claim.ScriptID, h.claim.RunID, key, data, h.claim.Limits.CacheBytes)
	if err != nil {
		h.recordDBError(ctx, err)
	}

	return stored, err
}

func (h *scriptHost) recordDBError(ctx context.Context, err error) {
	if ctx.Err() != nil && (errors.Is(err, ctx.Err()) || errors.Is(err, sql.ErrTxDone)) {
		return
	}

	h.dbErr = err
}

func (h *scriptHost) Log(line string) {
	h.logs = append(h.logs, h.secrets.Redact(line))
}

func (h *scriptHost) Now() int64 {
	return h.runner.Clock.Now().UnixMilli()
}
