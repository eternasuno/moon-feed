package llm

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

// Usage records LLM tokens per UTC day. Its errors are database errors.
type Usage struct {
	DB       *store.DB
	Clock    clock.Clock
	NewID    ids.NewID
	Settings *settings.Service
}

func day(now time.Time) string {
	return now.UTC().Format(time.DateOnly)
}

// Today returns the tokens recorded for the current UTC day.
func (u *Usage) Today(ctx context.Context) (int64, error) {
	var tokens int64
	err := u.DB.Read.QueryRowContext(ctx, `SELECT tokens FROM llm_usage WHERE day = ?`,
		day(u.Clock.Now())).Scan(&tokens)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	return tokens, err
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

// Add adds tokens to the current UTC day in one short transaction.
func (u *Usage) Add(ctx context.Context, tokens int64) error {
	if tokens <= 0 {
		return nil
	}

	return u.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO llm_usage (id, day, tokens) VALUES (?, ?, ?)
			ON CONFLICT (day) DO UPDATE SET tokens = tokens + excluded.tokens`,
			u.NewID(), day(u.Clock.Now()), tokens)

		return err
	})
}
