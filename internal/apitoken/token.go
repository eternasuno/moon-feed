package apitoken

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

const (
	secretPrefix     = "mft_"
	secretLength     = 47
	lastUsedInterval = time.Minute
)

// ErrUnauthorized reports an invalid, missing, or expired token.
var ErrUnauthorized = &apperr.Error{Code: apperr.CodeUnauthorized, Message: "invalid or expired token"}

func (s *Service) Authenticate(ctx context.Context, secret string) (Token, error) {
	if len(secret) != secretLength || !strings.HasPrefix(secret, secretPrefix) {
		return Token{}, ErrUnauthorized
	}

	token, err := scanToken(s.DB.Read.QueryRowContext(ctx, selectMetadata+` WHERE token_hash = ?`, hashSecret(secret)))
	if errors.Is(err, sql.ErrNoRows) {
		return Token{}, ErrUnauthorized
	}

	if err != nil {
		return Token{}, fmt.Errorf("look up API token: %w", err)
	}

	now := s.Clock.Now().UnixMilli()
	if isExpired(token.ExpiresAt, now) {
		return Token{}, ErrUnauthorized
	}

	cutoff := now - lastUsedInterval.Milliseconds()
	if token.LastUsedAt != nil && *token.LastUsedAt > cutoff {
		return token, nil
	}

	token.LastUsedAt, err = s.updateLastUsed(ctx, token.ID, now, cutoff)
	if err != nil {
		return Token{}, err
	}

	return token, nil
}

func (s *Service) updateLastUsed(ctx context.Context, id string, now, cutoff int64) (*int64, error) {
	result, err := s.DB.Write.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ?
		WHERE id = ? AND (last_used_at IS NULL OR last_used_at <= ?)`, now, id, cutoff)
	if err != nil {
		return nil, fmt.Errorf("update API token last use: %w", err)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("update API token last use: %w", err)
	}

	if count != 0 {
		return &now, nil
	}

	// A concurrent authentication or deletion can leave the guarded update with no match.
	var lastUsedAt *int64
	err = s.DB.Read.QueryRowContext(ctx, `SELECT last_used_at FROM api_tokens WHERE id = ?`, id).Scan(&lastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthorized
	}

	if err != nil {
		return nil, fmt.Errorf("read API token last use: %w", err)
	}

	return lastUsedAt, nil
}

func generateSecret(source io.Reader) (string, error) {
	var random [32]byte
	if _, err := io.ReadFull(source, random[:]); err != nil {
		return "", fmt.Errorf("generate API token: %w", err)
	}

	return secretPrefix + base64.RawURLEncoding.EncodeToString(random[:]), nil
}

func hashSecret(secret string) string {
	hash := sha256.Sum256([]byte(secret))

	return hex.EncodeToString(hash[:])
}
