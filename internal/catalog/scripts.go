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

type ScriptSummary struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	IntervalMin     *int     `json:"interval_min"`
	Status          string   `json:"status"`
	LastStartedAt   *int64   `json:"last_started_at"`
	LastFinishedAt  *int64   `json:"last_finished_at"`
	LastSuccessAt   *int64   `json:"last_success_at"`
	LastError       string   `json:"last_error"`
	SubscriptionIDs []string `json:"subscription_ids"`
}

type ScriptDetail struct {
	ScriptSummary
	Code     string   `json:"code"`
	LastLogs []string `json:"last_logs"`
}

type ScriptInput struct {
	Name            string   `json:"name"`
	Code            string   `json:"code"`
	IntervalMin     *int     `json:"interval_min,omitempty"`
	SubscriptionIDs []string `json:"subscription_ids"`
}

// ScriptPatch changes only the fields present; an explicit null interval follows the global default.
type ScriptPatch struct {
	Name            *string       `json:"name,omitempty"`
	Code            *string       `json:"code,omitempty"`
	IntervalMin     Optional[int] `json:"interval_min,omitzero"`
	SubscriptionIDs *[]string     `json:"subscription_ids,omitempty"`
}

const selectScript = `SELECT id, name, interval_min,
	CASE WHEN next_run_at IS NULL AND last_started_at IS NOT NULL THEN 'running'
	     WHEN last_finished_at IS NULL THEN 'never'
	     ELSE last_status END,
	last_started_at, last_finished_at, last_success_at, last_error,
	(SELECT json_group_array(subscription_id ORDER BY created_at, id)
	 FROM script_subscriptions WHERE script_id = scripts.id)`

const selectScriptDetail = selectScript + `, code, last_logs FROM scripts WHERE id = ?`

func scanScript(row rowScanner, summary *ScriptSummary, extra ...any) error {
	var subscriptions string
	fields := []any{&summary.ID, &summary.Name, &summary.IntervalMin, &summary.Status,
		&summary.LastStartedAt, &summary.LastFinishedAt, &summary.LastSuccessAt, &summary.LastError, &subscriptions}
	if err := row.Scan(append(fields, extra...)...); err != nil {
		return err
	}

	if err := json.Unmarshal([]byte(subscriptions), &summary.SubscriptionIDs); err != nil {
		return fmt.Errorf("decode script selections: %w", err)
	}

	return nil
}

func scanScriptDetail(row *sql.Row) (ScriptDetail, error) {
	var script ScriptDetail
	var logs string
	err := scanScript(row, &script.ScriptSummary, &script.Code, &logs)
	if errors.Is(err, sql.ErrNoRows) {
		return ScriptDetail{}, apperr.ErrNotFound
	}

	if err != nil {
		return ScriptDetail{}, err
	}

	if err := json.Unmarshal([]byte(logs), &script.LastLogs); err != nil {
		return ScriptDetail{}, fmt.Errorf("decode script logs: %w", err)
	}

	if script.LastLogs == nil {
		script.LastLogs = []string{}
	}

	return script, nil
}

func (s *Service) ListScripts(ctx context.Context) ([]ScriptSummary, error) {
	rows, err := s.DB.Read.QueryContext(ctx, selectScript+` FROM scripts ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("list scripts: %w", err)
	}

	defer func() { _ = rows.Close() }()
	result := []ScriptSummary{}
	for rows.Next() {
		var script ScriptSummary
		if err := scanScript(rows, &script); err != nil {
			return nil, fmt.Errorf("list scripts: %w", err)
		}

		result = append(result, script)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list scripts: %w", err)
	}

	return result, nil
}

func (s *Service) GetScript(ctx context.Context, id string) (ScriptDetail, error) {
	script, err := scanScriptDetail(s.DB.Read.QueryRowContext(ctx, selectScriptDetail, id))
	if err != nil {
		return ScriptDetail{}, fmt.Errorf("get script: %w", err)
	}

	return script, nil
}

func (s *Service) CreateScript(ctx context.Context, input ScriptInput) (ScriptDetail, error) {
	if err := s.checkCode(input.Code); err != nil {
		return ScriptDetail{}, err
	}

	name := strings.TrimSpace(input.Name)
	patch := ScriptPatch{Name: &name, IntervalMin: Optional[int]{Set: true, Value: input.IntervalMin}}
	if err := validateScriptPatch(patch, s.Settings.Get().MinIntervalMin); err != nil {
		return ScriptDetail{}, err
	}

	script := ScriptDetail{ScriptSummary: ScriptSummary{ID: s.NewID(), Name: name,
		IntervalMin: input.IntervalMin, Status: "never"}, Code: input.Code, LastLogs: []string{}}
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		now := s.Clock.Now().UnixMilli()
		_, err := tx.ExecContext(ctx, `INSERT INTO scripts
			(id, name, code, interval_min, next_run_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			script.ID, name, input.Code, input.IntervalMin, now, now, now)
		if err != nil {
			return err
		}

		script.SubscriptionIDs, err = s.insertSelections(ctx, tx, script.ID, input.SubscriptionIDs, now)

		return err
	})
	if err != nil {
		return ScriptDetail{}, fmt.Errorf("create script: %w", err)
	}

	return script, nil
}

func (s *Service) UpdateScript(ctx context.Context, id string, patch ScriptPatch) (ScriptDetail, error) {
	if patch.Code != nil {
		if err := s.checkCode(*patch.Code); err != nil {
			return ScriptDetail{}, err
		}
	}

	if err := validateScriptPatch(patch, s.Settings.Get().MinIntervalMin); err != nil {
		return ScriptDetail{}, err
	}

	var script ScriptDetail
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		now := s.Clock.Now().UnixMilli()
		if err := updateScriptRow(ctx, tx, id, patch, s.Settings.Get().DefaultIntervalMin, now); err != nil {
			return err
		}

		if err := s.replaceSelections(ctx, tx, id, patch.SubscriptionIDs, now); err != nil {
			return err
		}

		var err error
		script, err = scanScriptDetail(tx.QueryRowContext(ctx, selectScriptDetail, id))

		return err
	})
	if err != nil {
		return ScriptDetail{}, fmt.Errorf("update script: %w", err)
	}

	return script, nil
}

// updateScriptRow moves the next run of an idle script when its effective interval changes.
func updateScriptRow(ctx context.Context, tx *sql.Tx, id string, patch ScriptPatch, defaultInterval int, now int64) error {
	var name *string
	if patch.Name != nil {
		trimmed := strings.TrimSpace(*patch.Name)
		name = &trimmed
	}

	result, err := tx.ExecContext(ctx, `UPDATE scripts SET
		name = coalesce(:name, name), code = coalesce(:code, code),
		interval_min = CASE WHEN :interval_set THEN :interval ELSE interval_min END,
		next_run_at = CASE WHEN next_run_at IS NOT NULL AND :interval_set
				AND coalesce(interval_min, :default) <> coalesce(:interval, :default)
			THEN max(:now, coalesce(CAST(last_finished_at + coalesce(:interval, :default) * :minute_ms AS INTEGER), :now))
			ELSE next_run_at END,
		updated_at = :now WHERE id = :id`,
		sql.Named("name", name), sql.Named("code", patch.Code),
		sql.Named("interval_set", patch.IntervalMin.Set), sql.Named("interval", patch.IntervalMin.Value),
		sql.Named("default", defaultInterval), sql.Named("now", now),
		sql.Named("minute_ms", time.Minute.Milliseconds()), sql.Named("id", id))

	return requireRow(result, err)
}

func (s *Service) replaceSelections(ctx context.Context, tx *sql.Tx, id string, subscriptions *[]string, now int64) error {
	if subscriptions == nil {
		return nil
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM script_subscriptions WHERE script_id = ?`, id); err != nil {
		return err
	}

	_, err := s.insertSelections(ctx, tx, id, *subscriptions, now)

	return err
}

func (s *Service) insertSelections(ctx context.Context, tx *sql.Tx, scriptID string, subscriptions []string, now int64) ([]string, error) {
	selection := make([]string, 0, len(subscriptions))
	seen := make(map[string]bool, len(subscriptions))
	for _, id := range subscriptions {
		if seen[id] {
			continue
		}

		result, err := tx.ExecContext(ctx, `INSERT INTO script_subscriptions (id, script_id, subscription_id, created_at)
			SELECT ?, ?, id, ? FROM subscriptions WHERE id = ?`, s.NewID(), scriptID, now, id)
		err = requireRow(result, err)
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, apperr.Validation("subscription_ids", fmt.Sprintf("unknown subscription %q", id))
		}

		if err != nil {
			return nil, err
		}

		selection = append(selection, id)
		seen[id] = true
	}

	return selection, nil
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

func validateScriptPatch(patch ScriptPatch, minInterval int) error {
	if patch.Name != nil && strings.TrimSpace(*patch.Name) == "" {
		return apperr.Validation("name", "is required")
	}

	interval := patch.IntervalMin.Value
	if interval != nil && *interval < minInterval {
		return apperr.Validation("interval_min", fmt.Sprintf("must be at least %d minutes", minInterval))
	}

	if interval != nil && *interval > settings.MaxIntervalMin {
		return apperr.Validation("interval_min", fmt.Sprintf("must be at most %d minutes", settings.MaxIntervalMin))
	}

	return nil
}
