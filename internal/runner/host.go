package runner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
	"golang.org/x/sync/errgroup"
)

type scriptHost struct {
	runner                       *Runner
	claim                        Claim
	secrets                      settings.Settings
	maxInputBytes, maxEntryBytes int
	touched                      map[string]struct{}
	memo                         map[string][]byte
	logs                         []string
	dbErr                        error
}

func (h *scriptHost) Feeds(ctx context.Context) ([]model.Feed, error) {
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(4)
	feeds := make([]model.Feed, len(h.claim.Subscriptions))
	var bytes atomic.Int64
	for i, sub := range h.claim.Subscriptions {
		if ctx.Err() != nil {
			break
		}

		group.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}

			feed, err := h.fetchWithinBudget(ctx, sub, &bytes)
			feeds[i] = feed

			return err
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	return feeds, nil
}

func (h *scriptHost) fetchWithinBudget(ctx context.Context, sub model.Subscription, bytes *atomic.Int64) (model.Feed, error) {
	feed, err := h.runner.Fetcher.Fetch(ctx, sub)
	if err != nil {
		return model.Feed{}, err
	}

	if bytes.Add(feedBytes(feed)) > int64(h.maxInputBytes) {
		return model.Feed{}, fmt.Errorf("decoded feeds exceed %d bytes", h.maxInputBytes)
	}

	return feed, nil
}

func feedBytes(feed model.Feed) int64 {
	size := int64(len(feed.ID)+len(feed.URL)) + textBytes(feed.Title, feed.Link, feed.Description)
	for _, item := range feed.Items {
		size += int64(len(item.ID)) + textBytes(item.Title, item.Link, item.Description, item.Content)
		if item.PubDate != nil {
			size += 8
		}
	}

	return size
}

func textBytes(fields ...*string) int64 {
	var size int64
	for _, field := range fields {
		if field != nil {
			size += int64(len(*field))
		}
	}

	return size
}

func (h *scriptHost) Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error) {
	return h.runner.Web.Fetch(ctx, req)
}

// LLM enforces the daily quota and records reported usage even when the reply is unusable.
func (h *scriptHost) LLM(ctx context.Context, req model.LLMRequest) (string, error) {
	exceeded, err := h.runner.Usage.Exceeded(ctx)
	if err != nil {
		h.recordDBError(ctx, err)

		return "", err
	}

	if exceeded {
		return "", errors.New("daily token limit exceeded")
	}

	reply, tokens, err := h.runner.LLM.Chat(ctx, req)
	if addErr := h.runner.Usage.Add(context.WithoutCancel(ctx), tokens); addErr != nil {
		h.recordDBError(ctx, addErr)

		return "", addErr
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

	data, found, err := h.runner.Cache.Lookup(ctx, h.claim.ScriptID, key)
	if err != nil {
		h.recordDBError(ctx, err)
	}

	if found && h.touched != nil {
		h.touched[key] = struct{}{}
	}

	return data, found, err
}

func (h *scriptHost) CachePut(ctx context.Context, key string, data []byte) (bool, error) {
	if len(data) > h.maxEntryBytes {
		return false, nil
	}

	if h.memo != nil {
		h.memo[key] = data

		return true, nil
	}

	stored, err := h.runner.Cache.Insert(ctx, h.claim.ScriptID, h.claim.RunID, key, data)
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
