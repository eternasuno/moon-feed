package llm

import (
	"context"
	"fmt"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

// Usage records dispatched LLM calls and tracks the daily quota.
type Usage struct {
	DB       *store.DB
	Clock    clock.Clock
	NewID    ids.NewID
	Settings *settings.Service
}

// Today returns the tokens recorded for the current UTC day.
func (u *Usage) Today(ctx context.Context) (int64, error) {
	now := u.Clock.Now().UTC()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)

	var tokens int64
	err := u.DB.Read.QueryRowContext(ctx, `SELECT COALESCE(SUM(COALESCE(input_tokens, 0) + COALESCE(output_tokens, 0)), 0)
		FROM llm_calls WHERE called_at >= ? AND called_at < ?`, start.UnixMilli(), end.UnixMilli()).Scan(&tokens)
	if err != nil {
		return 0, fmt.Errorf("read daily LLM usage: %w", err)
	}

	return tokens, nil
}

// Exceeded reports whether today's usage has reached a positive daily limit.
func (u *Usage) Exceeded(ctx context.Context) (bool, error) {
	limit := u.Settings.Get().LLMDailyTokenLimit
	if limit == 0 {
		return false, nil
	}

	tokens, err := u.Today(ctx)

	return tokens >= limit, err
}

// Record persists a dispatched call, including failures and calls without token counts.
func (u *Usage) Record(ctx context.Context, scriptID string, usage model.LLMUsage, callErr error) error {
	status, message := "succeeded", ""
	if callErr != nil {
		status = "failed"
		message = u.Settings.Get().Redact(callErr.Error())
	}

	_, err := u.DB.Write.ExecContext(ctx, `INSERT INTO llm_calls
		(id, script_id, model, status, error, input_tokens, output_tokens, called_at)
		VALUES (?, (SELECT id FROM scripts WHERE id = ?), ?, ?, ?, ?, ?, ?)`,
		u.NewID(), scriptID, usage.Model, status, message, usage.InputTokens, usage.OutputTokens, u.Clock.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("record LLM call: %w", err)
	}

	return nil
}

// Prune deletes calls older than the retention window.
func (u *Usage) Prune(ctx context.Context) error {
	cutoff := u.Clock.Now().Add(-settings.LLMCallRetention).UnixMilli()
	_, err := u.DB.Write.ExecContext(ctx, `DELETE FROM llm_calls WHERE called_at < ?`, cutoff)
	if err != nil {
		return fmt.Errorf("prune LLM calls: %w", err)
	}

	return nil
}
