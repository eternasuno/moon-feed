package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/settings"
)

const (
	scriptActive = "active"
	scriptPaused = "paused"
	jobIdle      = "idle"
	jobRunning   = "running"
)

type ScriptInput struct {
	Name        string   `json:"name"`
	Code        string   `json:"code"`
	Status      *string  `json:"status,omitempty"`
	IntervalMin *int     `json:"interval_min,omitempty"`
	TimeoutSec  *int     `json:"timeout_sec,omitempty"`
	MemoryMiB   *int     `json:"memory_mib,omitempty"`
	CacheMiB    *int     `json:"cache_mib,omitempty"`
	FeedIDs     []string `json:"feed_ids"`
	// AuthRequired protects the output with HTTP Basic auth; omitted means false.
	AuthRequired bool `json:"auth_required,omitzero"`
}

type ScriptPatch struct {
	Name        *string       `json:"name,omitempty"`
	Code        *string       `json:"code,omitempty"`
	Status      *string       `json:"status,omitempty"`
	IntervalMin Optional[int] `json:"interval_min,omitzero"`
	TimeoutSec  Optional[int] `json:"timeout_sec,omitzero"`
	MemoryMiB   Optional[int] `json:"memory_mib,omitzero"`
	CacheMiB    Optional[int] `json:"cache_mib,omitzero"`
	FeedIDs     *[]string     `json:"feed_ids,omitempty"`
	// AuthRequired, when present, replaces the output protection flag.
	AuthRequired *bool `json:"auth_required,omitempty"`
}

func (s *Service) CreateScript(ctx context.Context, input ScriptInput) (ScriptDetail, error) {
	if err := s.checkCode(input.Code); err != nil {
		return ScriptDetail{}, err
	}

	name := strings.TrimSpace(input.Name)
	patch := ScriptPatch{Name: &name, Status: input.Status,
		IntervalMin: Optional[int]{Set: true, Value: input.IntervalMin},
		TimeoutSec:  Optional[int]{Set: true, Value: input.TimeoutSec},
		MemoryMiB:   Optional[int]{Set: true, Value: input.MemoryMiB},
		CacheMiB:    Optional[int]{Set: true, Value: input.CacheMiB}}
	if err := validateScriptPatch(patch); err != nil {
		return ScriptDetail{}, err
	}

	script := ScriptDetail{ScriptSummary: ScriptSummary{ID: s.NewID(), Name: name,
		Status: scriptActive, State: jobIdle, IntervalMin: input.IntervalMin,
		TimeoutSec: input.TimeoutSec, MemoryMiB: input.MemoryMiB, CacheMiB: input.CacheMiB,
		AuthRequired: input.AuthRequired},
		Code: input.Code, LastLogs: []string{}}
	if input.Status != nil {
		script.Status = *input.Status
	}

	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		return s.insertScript(ctx, tx, &script, input.FeedIDs, s.Clock.Now().UnixMilli())
	})
	if err != nil {
		return ScriptDetail{}, fmt.Errorf("create script: %w", err)
	}

	return script, nil
}

func (s *Service) insertScript(ctx context.Context, tx *sql.Tx, script *ScriptDetail, feedIDs []string, now int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO scripts
		(id, name, code, status, interval_min, timeout_sec, memory_mib, cache_mib, auth_required, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, script.ID, script.Name, script.Code, script.Status,
		script.IntervalMin, script.TimeoutSec, script.MemoryMiB, script.CacheMiB, script.AuthRequired, now, now)
	if err != nil {
		return err
	}

	script.FeedIDs, err = s.insertFeeds(ctx, tx, script.ID, feedIDs, now)
	if err != nil {
		return err
	}

	if script.Status == scriptActive {
		script.NextRunAt = &now
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO jobs (id, script_id, state, next_run_at) VALUES (?, ?, ?, ?)`,
		s.NewID(), script.ID, script.State, script.NextRunAt)

	return err
}

func (s *Service) UpdateScript(ctx context.Context, id string, patch ScriptPatch) (ScriptDetail, error) {
	if patch.Code != nil {
		if err := s.checkCode(*patch.Code); err != nil {
			return ScriptDetail{}, err
		}
	}

	if patch.Name != nil {
		patch.Name = new(strings.TrimSpace(*patch.Name))
	}

	if err := validateScriptPatch(patch); err != nil {
		return ScriptDetail{}, err
	}

	var script ScriptDetail
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		var err error
		script, err = s.updateScript(ctx, tx, id, patch)

		return err
	})
	if err != nil {
		return ScriptDetail{}, fmt.Errorf("update script: %w", err)
	}

	return script, nil
}

func (s *Service) updateScript(ctx context.Context, tx *sql.Tx, id string, patch ScriptPatch) (ScriptDetail, error) {
	changesSchedule := patch.Status != nil || patch.IntervalMin.Set
	var previousStatus string
	var previousInterval *int
	if changesSchedule {
		var err error
		previousStatus, previousInterval, err = readScriptSchedule(ctx, tx, id)
		if err != nil {
			return ScriptDetail{}, err
		}
	}

	now := s.Clock.Now().UnixMilli()
	if err := updateScriptRow(ctx, tx, id, patch, now); err != nil {
		return ScriptDetail{}, err
	}

	if err := s.replaceFeeds(ctx, tx, id, patch.FeedIDs, now); err != nil {
		return ScriptDetail{}, err
	}

	script, err := scanScriptDetail(tx.QueryRowContext(ctx, selectScriptDetail, id))
	if err != nil || !changesSchedule {
		return script, err
	}

	defaultInterval := s.Settings.Get().DefaultIntervalMin
	if err := rescheduleJob(ctx, tx, &script.ScriptSummary, previousStatus, intervalOrDefault(previousInterval, defaultInterval), defaultInterval, now); err != nil {
		return ScriptDetail{}, err
	}

	return script, nil
}

func readScriptSchedule(ctx context.Context, tx *sql.Tx, id string) (string, *int, error) {
	var status string
	var interval *int
	err := tx.QueryRowContext(ctx, `SELECT status, interval_min FROM scripts WHERE id = ?`, id).
		Scan(&status, &interval)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, apperr.ErrNotFound
	}

	return status, interval, err
}

func updateScriptRow(ctx context.Context, tx *sql.Tx, id string, patch ScriptPatch, now int64) error {
	result, err := tx.ExecContext(ctx, `UPDATE scripts SET
		name = coalesce(?, name), code = coalesce(?, code), status = coalesce(?, status),
		interval_min = CASE WHEN ? THEN ? ELSE interval_min END,
		timeout_sec = CASE WHEN ? THEN ? ELSE timeout_sec END,
		memory_mib = CASE WHEN ? THEN ? ELSE memory_mib END,
		cache_mib = CASE WHEN ? THEN ? ELSE cache_mib END,
		auth_required = coalesce(?, auth_required),
		updated_at = ? WHERE id = ?`, patch.Name, patch.Code, patch.Status,
		patch.IntervalMin.Set, patch.IntervalMin.Value, patch.TimeoutSec.Set, patch.TimeoutSec.Value,
		patch.MemoryMiB.Set, patch.MemoryMiB.Value, patch.CacheMiB.Set, patch.CacheMiB.Value,
		patch.AuthRequired, now, id)

	return requireRow(result, err)
}

func rescheduleJob(ctx context.Context, tx *sql.Tx, script *ScriptSummary, previousStatus string, previousInterval, defaultInterval int, now int64) error {
	if script.State != jobIdle {
		return nil
	}

	var nextRunAt *int64
	interval := intervalOrDefault(script.IntervalMin, defaultInterval)
	switch {
	case script.Status == scriptPaused:
		if script.NextRunAt == nil {
			return nil
		}
	case previousStatus == scriptPaused || interval != previousInterval:
		due := now
		if script.LastRun != nil {
			due = max(now, script.LastRun.FinishedAt+int64(interval)*time.Minute.Milliseconds())
		}

		nextRunAt = &due
	default:
		return nil
	}

	_, err := tx.ExecContext(ctx, `UPDATE jobs SET next_run_at = ? WHERE script_id = ?`, nextRunAt, script.ID)
	script.NextRunAt = nextRunAt

	return err
}

func intervalOrDefault(interval *int, fallback int) int {
	if interval != nil {
		return *interval
	}

	return fallback
}

func (s *Service) replaceFeeds(ctx context.Context, tx *sql.Tx, id string, feeds *[]string, now int64) error {
	if feeds == nil {
		return nil
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM script_feeds WHERE script_id = ?`, id); err != nil {
		return err
	}

	_, err := s.insertFeeds(ctx, tx, id, *feeds, now)

	return err
}

func (s *Service) insertFeeds(ctx context.Context, tx *sql.Tx, scriptID string, feeds []string, now int64) ([]string, error) {
	type feedLink struct {
		ID     string `json:"id"`
		FeedID string `json:"feed_id"`
	}

	selection := make([]string, 0, len(feeds))
	links := make([]feedLink, 0, len(feeds))
	seen := make(map[string]bool, len(feeds))
	for _, id := range feeds {
		if seen[id] {
			continue
		}

		seen[id] = true
		selection = append(selection, id)
		links = append(links, feedLink{ID: s.NewID(), FeedID: id})
	}

	if len(selection) == 0 {
		return selection, nil
	}

	encoded, err := json.Marshal(links)
	if err != nil {
		return nil, fmt.Errorf("encode script feed links: %w", err)
	}

	if err := insertFeedLinks(ctx, tx, scriptID, string(encoded), selection, now); err != nil {
		return nil, err
	}

	return selection, nil
}

func insertFeedLinks(ctx context.Context, tx *sql.Tx, scriptID, links string, selection []string, now int64) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO script_feeds (id, script_id, feed_id, created_at)
		SELECT link.value ->> '$.id', ?, feeds.id, ?
		FROM json_each(?) AS link JOIN feeds ON feeds.id = (link.value ->> '$.feed_id')`, scriptID, now, links)
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count == int64(len(selection)) {
		return nil
	}

	var index int
	err = tx.QueryRowContext(ctx, `SELECT link.key FROM json_each(?) AS link
		WHERE NOT EXISTS (SELECT 1 FROM feeds WHERE id = (link.value ->> '$.feed_id'))
		ORDER BY link.key LIMIT ?`, links, 1).Scan(&index)
	if err != nil {
		return err
	}

	return apperr.Validation("feed_ids", fmt.Sprintf("unknown feed %q", selection[index]))
}

func (s *Service) DeleteScript(ctx context.Context, id string) error {
	result, err := s.DB.Write.ExecContext(ctx, `DELETE FROM scripts WHERE id = ?`, id)
	if err := requireRow(result, err); err != nil {
		return fmt.Errorf("delete script: %w", err)
	}

	return nil
}

func (s *Service) checkCode(code string) error {
	if err := s.Compiler.Check(code); err != nil {
		return apperr.Validation("code", err.Error())
	}

	return nil
}

func validateScriptLimit(field string, value Optional[int], minValue, maxValue int, unit string) error {
	if !value.Set || value.Value == nil {
		return nil
	}

	if *value.Value < minValue {
		return apperr.Validation(field, fmt.Sprintf("must be at least %d%s", minValue, unit))
	}

	if *value.Value > maxValue {
		return apperr.Validation(field, fmt.Sprintf("must be at most %d%s", maxValue, unit))
	}

	return nil
}

func validateScriptPatch(patch ScriptPatch) error {
	if patch.Name != nil && *patch.Name == "" {
		return apperr.Validation("name", "is required")
	}

	if patch.Status != nil && *patch.Status != scriptActive && *patch.Status != scriptPaused {
		return apperr.Validation("status", "must be active or paused")
	}

	for _, limit := range []struct {
		field    string
		value    Optional[int]
		min, max int
		unit     string
	}{
		{"interval_min", patch.IntervalMin, settings.MinIntervalMin, settings.MaxIntervalMin, " minutes"},
		{"timeout_sec", patch.TimeoutSec, settings.MinTimeoutSec, settings.MaxTimeoutSec, " seconds"},
		{"memory_mib", patch.MemoryMiB, settings.MinMemoryMiB, settings.MaxMemoryMiB, " MiB"},
		{"cache_mib", patch.CacheMiB, settings.MinCacheMiB, settings.MaxCacheMiB, " MiB"},
	} {
		if err := validateScriptLimit(limit.field, limit.value, limit.min, limit.max, limit.unit); err != nil {
			return err
		}
	}

	return nil
}
