package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

type Feed struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	URL       string      `json:"url"`
	MaxItems  *int        `json:"max_items"`
	CreatedAt int64       `json:"created_at"`
	UsedBy    []ScriptRef `json:"used_by"`
}

type ScriptRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type FeedInput struct {
	Name     string `json:"name,omitempty"`
	URL      string `json:"url"`
	MaxItems *int   `json:"max_items,omitempty"`
}

// FeedPatch changes only the fields present; an explicit null N follows the global default.
type FeedPatch struct {
	Name     *string       `json:"name,omitempty"`
	URL      *string       `json:"url,omitempty"`
	MaxItems Optional[int] `json:"max_items,omitzero"`
}

const selectFeed = `SELECT s.id, s.name, s.url, s.max_items, s.created_at,
	(SELECT json_group_array(json_object('id', p.id, 'name', p.name) ORDER BY p.name, p.id)
	 FROM script_feeds AS ss JOIN scripts AS p ON p.id = ss.script_id
	 WHERE ss.feed_id = s.id)
	FROM feeds AS s`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanFeed(row rowScanner) (Feed, error) {
	var feed Feed
	var usedBy string
	if err := row.Scan(&feed.ID, &feed.Name, &feed.URL, &feed.MaxItems, &feed.CreatedAt, &usedBy); err != nil {
		return Feed{}, err
	}

	if err := json.Unmarshal([]byte(usedBy), &feed.UsedBy); err != nil {
		return Feed{}, fmt.Errorf("decode feed usage: %w", err)
	}

	return feed, nil
}

func (s *Service) ListFeeds(ctx context.Context) ([]Feed, error) {
	rows, err := s.DB.Read.QueryContext(ctx, selectFeed+` ORDER BY s.name, s.id`)
	if err != nil {
		return nil, fmt.Errorf("list feeds: %w", err)
	}

	defer func() { _ = rows.Close() }()
	result := []Feed{}
	for rows.Next() {
		feed, err := scanFeed(rows)
		if err != nil {
			return nil, fmt.Errorf("list feeds: %w", err)
		}

		result = append(result, feed)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list feeds: %w", err)
	}

	return result, nil
}

func (s *Service) GetFeed(ctx context.Context, id string) (Feed, error) {
	feed, err := scanFeed(s.DB.Read.QueryRowContext(ctx, selectFeed+` WHERE s.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		err = apperr.ErrNotFound
	}

	if err != nil {
		return Feed{}, fmt.Errorf("get feed: %w", err)
	}

	return feed, nil
}

func (s *Service) CreateFeed(ctx context.Context, input FeedInput) (Feed, error) {
	if err := validateMaxItems(input.MaxItems); err != nil {
		return Feed{}, err
	}

	title, err := s.checkFeed(ctx, input.URL)
	if err != nil {
		return Feed{}, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = title
	}

	feed := Feed{ID: s.NewID(), Name: name, URL: input.URL,
		MaxItems: input.MaxItems, CreatedAt: s.Clock.Now().UnixMilli(), UsedBy: []ScriptRef{}}
	_, err = s.DB.Write.ExecContext(ctx, `INSERT INTO feeds
		(id, name, url, max_items, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		feed.ID, feed.Name, feed.URL, feed.MaxItems, feed.CreatedAt, feed.CreatedAt)
	if err != nil {
		return Feed{}, fmt.Errorf("create feed: %w", err)
	}

	return feed, nil
}

func (s *Service) UpdateFeed(ctx context.Context, id string, patch FeedPatch) (Feed, error) {
	if err := validateMaxItems(patch.MaxItems.Value); err != nil {
		return Feed{}, err
	}

	checkedURL, err := s.checkURLChange(ctx, id, patch.URL)
	if err != nil {
		return Feed{}, err
	}

	var feed Feed
	err = s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE feeds SET
			name = coalesce(?, name), url = coalesce(?, url),
			max_items = CASE WHEN ? THEN ? ELSE max_items END, updated_at = ?
			WHERE id = ?`, patch.Name, checkedURL, patch.MaxItems.Set, patch.MaxItems.Value, s.Clock.Now().UnixMilli(), id)
		if err := requireRow(result, err); err != nil {
			return err
		}

		feed, err = scanFeed(tx.QueryRowContext(ctx, selectFeed+` WHERE s.id = ?`, id))

		return err
	})
	if err != nil {
		return Feed{}, fmt.Errorf("update feed: %w", err)
	}

	return feed, nil
}

func (s *Service) checkURLChange(ctx context.Context, id string, requested *string) (*string, error) {
	if requested == nil {
		return nil, nil
	}

	var current string
	err := s.DB.Read.QueryRowContext(ctx, `SELECT url FROM feeds WHERE id = ?`, id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		err = apperr.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("read feed URL: %w", err)
	}

	if *requested == current {
		return requested, nil
	}

	if _, err := s.checkFeed(ctx, *requested); err != nil {
		return nil, err
	}

	return requested, nil
}

func (s *Service) DeleteFeed(ctx context.Context, id string) error {
	result, err := s.DB.Write.ExecContext(ctx, `DELETE FROM feeds WHERE id = ?`, id)
	if err := requireRow(result, err); err != nil {
		return fmt.Errorf("delete feed: %w", err)
	}

	return nil
}

func validateMaxItems(maxItems *int) error {
	if maxItems != nil && (*maxItems < 1 || *maxItems > 500) {
		return apperr.Validation("max_items", "must be between 1 and 500")
	}

	return nil
}

func (s *Service) checkFeed(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", apperr.Validation("url", "must be an absolute http(s) URL")
	}

	title, err := s.Checker.Check(ctx, raw)
	if err != nil {
		return "", apperr.Validation("url", err.Error())
	}

	return title, nil
}
