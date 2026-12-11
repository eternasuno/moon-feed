// Package apitoken provides API tokens that authenticate the external API.
package apitoken

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/store"
)

// MaxTokens caps the number of stored tokens, including expired tokens.
const MaxTokens = 20

// maxExpiresAt is 9999-12-31T23:59:59.999Z in Unix milliseconds.
const maxExpiresAt = 253402300799999

type Service struct {
	DB    *store.DB
	Clock clock.Clock
	NewID ids.NewID
	Rand  io.Reader // Source of token bytes; crypto/rand.Reader in production.
}

type Token struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Hint       string `json:"hint"`
	CreatedAt  int64  `json:"created_at"`
	ExpiresAt  *int64 `json:"expires_at"`
	LastUsedAt *int64 `json:"last_used_at"`
	Expired    bool   `json:"expired"`
}

type Created struct {
	Token
	Secret string `json:"token"` // Plaintext, returned only on creation.
}

type CreateInput struct {
	Name      string `json:"name"`
	ExpiresAt *int64 `json:"expires_at"` // UTC ms; nil means no expiry.
}

func (s *Service) Create(ctx context.Context, input CreateInput) (Created, error) {
	name := strings.TrimSpace(input.Name)
	now := s.Clock.Now().UnixMilli()
	if err := validateInput(name, input.ExpiresAt, now); err != nil {
		return Created{}, err
	}

	secret, err := generateSecret(s.Rand)
	if err != nil {
		return Created{}, err
	}

	token := Token{Name: name, Hint: secret[len(secret)-4:], CreatedAt: now, ExpiresAt: input.ExpiresAt}
	hash := hashSecret(secret)
	if err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM api_tokens`).Scan(&count); err != nil {
			return err
		}

		if count >= MaxTokens {
			return apperr.Validation("", "at most 20 tokens; delete one first")
		}

		token.ID = s.NewID()
		_, err := tx.ExecContext(ctx, `INSERT INTO api_tokens (id, name, token_hash, hint, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?)`, token.ID, token.Name, hash, token.Hint, token.CreatedAt, token.ExpiresAt)

		return err
	}); err != nil {
		return Created{}, fmt.Errorf("create API token: %w", err)
	}

	return Created{Token: token, Secret: secret}, nil
}

func validateInput(name string, expiresAt *int64, now int64) error {
	if name == "" {
		return apperr.Validation("name", "is required")
	}

	if utf8.RuneCountInString(name) > 64 {
		return apperr.Validation("name", "must be at most 64 characters")
	}

	if strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return apperr.Validation("name", "must not contain control characters")
	}

	if expiresAt != nil && *expiresAt > maxExpiresAt {
		return apperr.Validation("expires_at", "must be before the year 10000")
	}

	if isExpired(expiresAt, now) {
		return apperr.Validation("expires_at", "must be in the future")
	}

	return nil
}

func (s *Service) List(ctx context.Context) ([]Token, error) {
	now := s.Clock.Now().UnixMilli()
	rows, err := s.DB.Read.QueryContext(ctx, selectMetadata+` ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list API tokens: %w", err)
	}

	defer func() { _ = rows.Close() }()
	tokens := []Token{}
	for rows.Next() {
		token, err := scanToken(rows)
		if err != nil {
			return nil, fmt.Errorf("list API tokens: %w", err)
		}

		token.Expired = isExpired(token.ExpiresAt, now)
		tokens = append(tokens, token)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list API tokens: %w", err)
	}

	return tokens, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	result, err := s.DB.Write.ExecContext(ctx, `DELETE FROM api_tokens WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete API token: %w", err)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete API token: %w", err)
	}

	if count == 0 {
		return fmt.Errorf("delete API token: %w", apperr.ErrNotFound)
	}

	return nil
}

const selectMetadata = `SELECT id, name, hint, created_at, expires_at, last_used_at FROM api_tokens`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanToken(row rowScanner) (Token, error) {
	var token Token
	err := row.Scan(&token.ID, &token.Name, &token.Hint, &token.CreatedAt, &token.ExpiresAt, &token.LastUsedAt)

	return token, err
}

func isExpired(expiresAt *int64, now int64) bool {
	return expiresAt != nil && *expiresAt <= now
}
