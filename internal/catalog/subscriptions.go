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

type Subscription struct {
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

type SubscriptionInput struct {
	Name     string `json:"name,omitempty"`
	URL      string `json:"url"`
	MaxItems *int   `json:"max_items,omitempty"`
}

// SubscriptionPatch changes only the fields present; an explicit null N follows the global default.
type SubscriptionPatch struct {
	Name     *string       `json:"name,omitempty"`
	URL      *string       `json:"url,omitempty"`
	MaxItems Optional[int] `json:"max_items,omitzero"`
}

const selectSubscription = `SELECT s.id, s.name, s.url, s.max_items, s.created_at,
	(SELECT json_group_array(json_object('id', p.id, 'name', p.name) ORDER BY p.name, p.id)
	 FROM script_subscriptions AS ss JOIN scripts AS p ON p.id = ss.script_id
	 WHERE ss.subscription_id = s.id)
	FROM subscriptions AS s`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSubscription(row rowScanner) (Subscription, error) {
	var sub Subscription
	var usedBy string
	if err := row.Scan(&sub.ID, &sub.Name, &sub.URL, &sub.MaxItems, &sub.CreatedAt, &usedBy); err != nil {
		return Subscription{}, err
	}

	if err := json.Unmarshal([]byte(usedBy), &sub.UsedBy); err != nil {
		return Subscription{}, fmt.Errorf("decode subscription usage: %w", err)
	}

	return sub, nil
}

func (s *Service) ListSubscriptions(ctx context.Context) ([]Subscription, error) {
	rows, err := s.DB.Read.QueryContext(ctx, selectSubscription+` ORDER BY s.name, s.id`)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions: %w", err)
	}

	defer func() { _ = rows.Close() }()
	result := []Subscription{}
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, fmt.Errorf("list subscriptions: %w", err)
		}

		result = append(result, sub)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list subscriptions: %w", err)
	}

	return result, nil
}

func (s *Service) GetSubscription(ctx context.Context, id string) (Subscription, error) {
	sub, err := scanSubscription(s.DB.Read.QueryRowContext(ctx, selectSubscription+` WHERE s.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		err = apperr.ErrNotFound
	}

	if err != nil {
		return Subscription{}, fmt.Errorf("get subscription: %w", err)
	}

	return sub, nil
}

func (s *Service) CreateSubscription(ctx context.Context, input SubscriptionInput) (Subscription, error) {
	if err := validateMaxItems(input.MaxItems); err != nil {
		return Subscription{}, err
	}

	title, err := s.checkFeed(ctx, input.URL)
	if err != nil {
		return Subscription{}, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = title
	}

	sub := Subscription{ID: s.NewID(), Name: name, URL: input.URL,
		MaxItems: input.MaxItems, CreatedAt: s.Clock.Now().UnixMilli(), UsedBy: []ScriptRef{}}
	_, err = s.DB.Write.ExecContext(ctx, `INSERT INTO subscriptions
		(id, name, url, max_items, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		sub.ID, sub.Name, sub.URL, sub.MaxItems, sub.CreatedAt, sub.CreatedAt)
	if err != nil {
		return Subscription{}, fmt.Errorf("create subscription: %w", err)
	}

	return sub, nil
}

func (s *Service) UpdateSubscription(ctx context.Context, id string, patch SubscriptionPatch) (Subscription, error) {
	if err := validateMaxItems(patch.MaxItems.Value); err != nil {
		return Subscription{}, err
	}

	checkedURL, err := s.checkURLChange(ctx, id, patch.URL)
	if err != nil {
		return Subscription{}, err
	}

	var sub Subscription
	err = s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE subscriptions SET
			name = coalesce(?, name), url = coalesce(?, url),
			max_items = CASE WHEN ? THEN ? ELSE max_items END, updated_at = ?
			WHERE id = ?`, patch.Name, checkedURL, patch.MaxItems.Set, patch.MaxItems.Value, s.Clock.Now().UnixMilli(), id)
		if err := requireRow(result, err); err != nil {
			return err
		}

		sub, err = scanSubscription(tx.QueryRowContext(ctx, selectSubscription+` WHERE s.id = ?`, id))

		return err
	})
	if err != nil {
		return Subscription{}, fmt.Errorf("update subscription: %w", err)
	}

	return sub, nil
}

func (s *Service) checkURLChange(ctx context.Context, id string, requested *string) (*string, error) {
	if requested == nil {
		return nil, nil
	}

	var current string
	err := s.DB.Read.QueryRowContext(ctx, `SELECT url FROM subscriptions WHERE id = ?`, id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		err = apperr.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("read subscription URL: %w", err)
	}

	if *requested == current {
		return requested, nil
	}

	if _, err := s.checkFeed(ctx, *requested); err != nil {
		return nil, err
	}

	return requested, nil
}

func (s *Service) DeleteSubscription(ctx context.Context, id string) error {
	result, err := s.DB.Write.ExecContext(ctx, `DELETE FROM subscriptions WHERE id = ?`, id)
	if err := requireRow(result, err); err != nil {
		return fmt.Errorf("delete subscription: %w", err)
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
