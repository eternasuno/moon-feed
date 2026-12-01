package source

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mmcdole/gofeed"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/settings"
)

const feedAccept = "application/rss+xml, application/atom+xml, application/feed+json, application/json, application/xml, text/xml;q=0.9, */*;q=0.8"

// Reader fetches and parses upstream feeds. Client must enforce the netguard policy.
type Reader struct {
	Client   *http.Client
	Settings func() settings.Fetch
	Clock    clock.Clock
}

// Read fetches a validated source and maps its feed to entries in source order.
func (r *Reader) Read(ctx context.Context, src Source) (Result, error) {
	if err := Validate(src); err != nil {
		return Result{}, err
	}

	cfg := r.Settings()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSec)*time.Second)
	defer cancel()

	body, err := r.fetch(ctx, src.Value, cfg)
	if err != nil {
		return Result{}, err
	}

	feed, err := gofeed.NewParser().Parse(bytes.NewReader(body))
	if err != nil {
		return Result{}, apperr.Upstream("parse feed: " + err.Error())
	}

	result := mapFeed(feed, r.Clock.Now())
	if len(result.Entries) == 0 {
		return Result{}, apperr.Upstream("feed has no items")
	}

	return result, nil
}

func (r *Reader) fetch(ctx context.Context, url string, cfg settings.Fetch) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, apperr.Upstream(err.Error())
	}

	req.Header.Set("User-Agent", cfg.UserAgent)
	req.Header.Set("Accept", feedAccept)

	res, err := r.Client.Do(req)
	if err != nil {
		return nil, apperr.Upstream(err.Error())
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return nil, apperr.Upstream(fmt.Sprintf("upstream returned HTTP %d", res.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, cfg.MaxBodyBytes+1))
	if err != nil {
		return nil, apperr.Upstream(err.Error())
	}

	if int64(len(body)) > cfg.MaxBodyBytes {
		return nil, apperr.Upstream(fmt.Sprintf("response exceeds %d bytes", cfg.MaxBodyBytes))
	}

	return body, nil
}

func mapFeed(feed *gofeed.Feed, now time.Time) Result {
	channel := Channel{
		Title:       feed.Title,
		Description: feed.Description,
		Link:        feed.Link,
		Language:    feed.Language,
	}
	if feed.Image != nil {
		channel.Image = feed.Image.URL
	}

	entries := make([]Entry, 0, len(feed.Items))
	for _, entry := range feed.Items {
		if entry != nil {
			entries = append(entries, mapEntry(entry, now))
		}
	}

	return Result{Channel: channel, Entries: entries}
}

func mapEntry(entry *gofeed.Item, now time.Time) Entry {
	published := entry.PublishedParsed
	if published == nil {
		published = entry.UpdatedParsed
	}

	publishedRaw := entry.Published
	if publishedRaw == "" {
		publishedRaw = entry.Updated
	}

	return Entry{
		GUID:         entry.GUID,
		PublishedRaw: publishedRaw,
		Item: item.Item{
			Title:       entry.Title,
			Link:        entry.Link,
			Description: entry.Description,
			Content:     entry.Content,
			Author:      authorName(entry),
			Categories:  entry.Categories,
			PubDate:     item.PubDate(published, now),
		},
	}.withTruncatedItem()
}

func authorName(entry *gofeed.Item) string {
	for _, author := range entry.Authors {
		if author != nil && author.Name != "" {
			return author.Name
		}
	}

	//lint:ignore SA1019 Preserve the fallback for feeds with only the legacy author field.
	if entry.Author != nil {
		//lint:ignore SA1019 Read the legacy author only after checking Authors.
		return entry.Author.Name
	}

	return ""
}
