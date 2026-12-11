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

func (s *Service) Authenticate(ctx context.Context, secret string) error {
	if len(secret) != secretLength || !strings.HasPrefix(secret, secretPrefix) {
		return ErrUnauthorized
	}

	var id string
	var expiresAt, lastUsedAt *int64
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id, expires_at, last_used_at FROM api_tokens WHERE token_hash = ?`, hashSecret(secret)).
		Scan(&id, &expiresAt, &lastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUnauthorized
	}

	if err != nil {
		return fmt.Errorf("look up API token: %w", err)
	}

	now := s.Clock.Now().UnixMilli()
	if isExpired(expiresAt, now) {
		return ErrUnauthorized
	}

	cutoff := now - lastUsedInterval.Milliseconds()
	if lastUsedAt != nil && *lastUsedAt > cutoff {
		return nil
	}

	return s.updateLastUsed(ctx, id, now, cutoff)
}

func (s *Service) updateLastUsed(ctx context.Context, id string, now, cutoff int64) error {
	result, err := s.DB.Write.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ?
		WHERE id = ? AND (last_used_at IS NULL OR last_used_at <= ?)`, now, id, cutoff)
	if err != nil {
		return fmt.Errorf("update API token last use: %w", err)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update API token last use: %w", err)
	}

	if count != 0 {
		return nil
	}

	// A concurrent authentication or deletion can leave the guarded update with no match.
	err = s.DB.Read.QueryRowContext(ctx, `SELECT id FROM api_tokens WHERE id = ?`, id).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUnauthorized
	}

	if err != nil {
		return fmt.Errorf("read API token last use: %w", err)
	}

	return nil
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
