package worker

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
	"golang.org/x/sync/errgroup"
)

var errFeedPanic = errors.New("feed fetch panicked")

func (h *childHost) Feeds(ctx context.Context) ([]model.FeedData, error) {
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(4)
	feeds := make([]model.FeedData, len(h.feeds))
	var decodedBytes atomic.Uint64
	var firstPanic atomic.Pointer[any]
	for i, config := range h.feeds {
		if ctx.Err() != nil {
			break
		}

		group.Go(func() error {
			return h.fetchFeed(ctx, config, &feeds[i], &decodedBytes, &firstPanic)
		})
	}

	err := group.Wait()
	// Re-raise on the Lua goroutine so sandbox.Run can record the panic.
	if value := firstPanic.Load(); value != nil {
		panic(*value)
	}

	if err != nil {
		return nil, err
	}

	return feeds, nil
}

func (h *childHost) fetchFeed(ctx context.Context, config model.Feed, dest *model.FeedData, decodedBytes *atomic.Uint64, firstPanic *atomic.Pointer[any]) (err error) {
	defer func() {
		if value := recover(); value != nil {
			firstPanic.CompareAndSwap(nil, &value)
			err = errFeedPanic
		}
	}()
	if err := ctx.Err(); err != nil {
		return err
	}

	feed, err := h.feedFetcher.Fetch(ctx, config)
	if err != nil {
		return err
	}

	if decodedBytes.Add(feedTextBytes(feed)) > h.memory {
		return fmt.Errorf("feed data exceeds the memory limit (%d MiB)", h.memory/uint64(settings.MiB(1)))
	}

	*dest = feed

	return nil
}

func feedTextBytes(feed model.FeedData) uint64 {
	size := uint64(len(feed.ID)) + uint64(len(feed.Name)) + uint64(len(feed.URL))
	size += optionalTextBytes(feed.Title, feed.Link, feed.Description)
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
