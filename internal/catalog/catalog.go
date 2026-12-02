// Package catalog manages feed subscriptions and script configuration.
package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

type Compiler interface {
	Check(code string) error
}

type FeedChecker interface {
	Check(ctx context.Context, url string) (string, error)
}

type Service struct {
	DB       *store.DB
	Clock    clock.Clock
	NewID    ids.NewID
	Settings *settings.Service
	Compiler Compiler
	Checker  FeedChecker
}

type Stats struct {
	Scripts       ScriptCounts `json:"scripts"`
	Subscriptions int          `json:"subscriptions"`
	Running       int          `json:"running"`
}

type ScriptCounts struct {
	Total     int `json:"total"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

func (s *Service) Stats(ctx context.Context) (Stats, error) {
	var stats Stats
	err := s.DB.Read.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COUNT(*) FILTER (WHERE last_status = 'succeeded'),
		COUNT(*) FILTER (WHERE last_status = 'failed' AND next_run_at IS NOT NULL),
		(SELECT COUNT(*) FROM subscriptions),
		COUNT(*) FILTER (WHERE next_run_at IS NULL AND last_started_at IS NOT NULL)
		FROM scripts`).Scan(&stats.Scripts.Total, &stats.Scripts.Succeeded,
		&stats.Scripts.Failed, &stats.Subscriptions, &stats.Running)
	if err != nil {
		return Stats{}, fmt.Errorf("read catalog stats: %w", err)
	}

	return stats, nil
}

func requireRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count == 0 {
		return apperr.ErrNotFound
	}

	return nil
}
