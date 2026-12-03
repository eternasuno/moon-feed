// Package catalog manages feeds and script configuration.
package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"time"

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
	Scripts ScriptCounts `json:"scripts"`
	Feeds   int          `json:"feeds"`
	Running int          `json:"running"`
	LLM     LLMUsage     `json:"llm"`
}

// LLMUsage is today's token usage (UTC) and the daily limit; a zero limit means unlimited.
type LLMUsage struct {
	TokensToday int64 `json:"tokens_today"`
	DailyLimit  int64 `json:"daily_limit"`
}

type ScriptCounts struct {
	Total     int `json:"total"`
	Active    int `json:"active"`
	Paused    int `json:"paused"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

func (s *Service) Stats(ctx context.Context) (Stats, error) {
	var stats Stats
	midnight := s.Clock.Now().UTC().Truncate(24 * time.Hour)
	err := s.DB.Read.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COUNT(*) FILTER (WHERE scripts.status = 'active'),
		COUNT(*) FILTER (WHERE scripts.status = 'paused'),
		COUNT(*) FILTER (WHERE latest.status = 'succeeded'),
		COUNT(*) FILTER (WHERE latest.status = 'failed'),
		(SELECT COUNT(*) FROM feeds),
		(SELECT COUNT(*) FROM jobs WHERE state = 'running'),
		COALESCE((SELECT SUM(COALESCE(input_tokens, 0) + COALESCE(output_tokens, 0))
			FROM llm_calls WHERE called_at >= ? AND called_at < ?), 0)
		FROM scripts`+joinLatestRun, midnight.UnixMilli(), midnight.AddDate(0, 0, 1).UnixMilli()).
		Scan(&stats.Scripts.Total, &stats.Scripts.Active, &stats.Scripts.Paused, &stats.Scripts.Succeeded,
			&stats.Scripts.Failed, &stats.Feeds, &stats.Running, &stats.LLM.TokensToday)
	if err != nil {
		return Stats{}, fmt.Errorf("read catalog stats: %w", err)
	}

	stats.LLM.DailyLimit = s.Settings.Get().LLMDailyTokenLimit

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
