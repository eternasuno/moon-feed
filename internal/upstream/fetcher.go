// Package upstream reads RSS and Atom feeds from configured URLs.
package upstream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/mmcdole/gofeed"
	"github.com/mmcdole/gofeed/rss"

	"github.com/eternasuno/moon-feed/internal/fingerprint"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// SettingsSource supplies the settings to use for each request.
type SettingsSource interface {
	Get() settings.Settings
}

// Fetcher reads upstream feeds. Client must enforce the netguard egress policy.
type Fetcher struct {
	Client   *http.Client
	Settings SettingsSource
}

// Fetch reads a configured feed and maps the first MaxItems entries, keeping the first of each item ID.
func (f *Fetcher) Fetch(ctx context.Context, feed model.Feed) (model.FeedData, error) {
	parsed, err := f.readFeed(ctx, feed.URL)
	if err != nil {
		return model.FeedData{}, fmt.Errorf("feed %q: %w", feed.Name, err)
	}

	return model.FeedData{
		ID:          feed.ID,
		Name:        feed.Name,
		URL:         feed.URL,
		Title:       optionalText(parsed.Title),
		Link:        optionalText(parsed.Link),
		Description: optionalText(parsed.Description),
		Items:       mapItems(feed.ID, parsed.Items[:min(len(parsed.Items), max(0, feed.MaxItems))]),
	}, nil
}

// Check verifies that the URL serves a supported feed and returns its channel title.
func (f *Fetcher) Check(ctx context.Context, url string) (title string, err error) {
	feed, err := f.readFeed(ctx, url)
	if err != nil {
		return "", err
	}

	return feed.Title, nil
}

func (f *Fetcher) readFeed(ctx context.Context, url string) (*gofeed.Feed, error) {
	cfg := f.Settings.Get()
	ctx, cancel := context.WithTimeout(ctx, settings.FetchTimeout)
	defer cancel()

	body, err := f.get(ctx, url, cfg)
	if err != nil {
		return nil, err
	}

	parser := gofeed.NewParser()
	parser.RSSTranslator = rssTranslator{}
	feed, err := parser.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}

	switch feed.FeedType {
	case "rss", "atom":
		return feed, nil
	default:
		return nil, fmt.Errorf("unsupported feed type %q", feed.FeedType)
	}
}

// rssTranslator maps native fields so extensions cannot fill in missing values.
type rssTranslator struct{}

func (rssTranslator) Translate(source any) (*gofeed.Feed, error) {
	feed, ok := source.(*rss.Feed)
	if !ok {
		return nil, fmt.Errorf("expected native RSS feed, got %T", source)
	}

	translated := &gofeed.Feed{
		FeedType: "rss", Title: feed.Title, Link: feed.Link, Description: feed.Description,
		Items: make([]*gofeed.Item, 0, len(feed.Items)),
	}
	for _, item := range feed.Items {
		translated.Items = append(translated.Items, &gofeed.Item{
			Title: item.Title, Link: item.Link, Description: item.Description, Content: item.Content,
			PublishedParsed: item.PubDateParsed,
		})
	}

	return translated, nil
}

func (f *Fetcher) get(ctx context.Context, feedURL string, cfg settings.Settings) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, errors.New("invalid feed URL")
	}

	req.Header.Set("User-Agent", cfg.UserAgent)
	res, err := f.Client.Do(req)
	if err != nil {
		// The client error includes the request URL, which can carry credentials.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}

		return nil, fmt.Errorf("fetch feed: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream returned HTTP %d", res.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, settings.MaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read feed body: %w", err)
	}

	if len(body) > settings.MaxBodyBytes {
		return nil, fmt.Errorf("response exceeds %d bytes", settings.MaxBodyBytes)
	}

	return body, nil
}

func mapItems(feedID string, entries []*gofeed.Item) []model.Item {
	items := make([]model.Item, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		item := model.Item{
			Title:       optionalText(entry.Title),
			Link:        optionalText(entry.Link),
			Description: optionalText(entry.Description),
			Content:     optionalText(entry.Content),
		}
		item.ID = fingerprint.Hash(&feedID, item.Title, item.Description, item.Content, item.Link)
		if _, duplicate := seen[item.ID]; duplicate {
			continue
		}

		date := entry.PublishedParsed
		if date == nil {
			date = entry.UpdatedParsed
		}

		if date != nil {
			item.PubDate = new(date.UnixMilli())
		}

		seen[item.ID] = struct{}{}
		items = append(items, item)
	}

	return items
}

func optionalText(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}
