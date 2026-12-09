package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

type ScriptSummary struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Status        string      `json:"status"`
	IntervalMin   *int        `json:"interval_min"`
	TimeoutSec    *int        `json:"timeout_sec"`
	MemoryMiB     *int        `json:"memory_mib"`
	CacheMiB      *int        `json:"cache_mib"`
	FeedIDs       []string    `json:"feed_ids"`
	AuthRequired  bool        `json:"auth_required"`
	State         string      `json:"state"`
	StartedAt     *int64      `json:"started_at"`
	NextRunAt     *int64      `json:"next_run_at"`
	LastSuccessAt *int64      `json:"last_success_at"`
	LastRun       *RunSummary `json:"last_run"`
}

type ScriptDetail struct {
	ScriptSummary
	Code     string   `json:"code"`
	LastLogs []string `json:"last_logs"`
}

const joinLatestRun = ` LEFT JOIN runs AS latest ON latest.id = (
	SELECT id FROM runs WHERE script_id = scripts.id ORDER BY started_at DESC, id DESC LIMIT 1
)`

const selectScript = `SELECT scripts.id, scripts.name, scripts.status, scripts.interval_min,
	scripts.timeout_sec, scripts.memory_mib, scripts.cache_mib, scripts.auth_required,
	(SELECT json_group_array(feed_id ORDER BY created_at, id) FROM script_feeds WHERE script_id = scripts.id),
	jobs.state, jobs.started_at, jobs.next_run_at, jobs.last_success_at,
	latest.id, coalesce(latest.started_at, 0), coalesce(latest.finished_at, 0),
	coalesce(latest.status, ''), coalesce(latest.error, ''), latest.item_count`

const scriptReadJoins = ` FROM scripts LEFT JOIN jobs ON jobs.script_id = scripts.id` + joinLatestRun

const selectScriptDetail = selectScript + `, scripts.code, coalesce(latest.logs, '[]')` + scriptReadJoins + ` WHERE scripts.id = ?`

func scanScript(row rowScanner, summary *ScriptSummary, extra ...any) error {
	var feeds string
	var runID *string
	var run RunSummary
	fields := []any{&summary.ID, &summary.Name, &summary.Status, &summary.IntervalMin,
		&summary.TimeoutSec, &summary.MemoryMiB, &summary.CacheMiB, &summary.AuthRequired, &feeds,
		&summary.State, &summary.StartedAt, &summary.NextRunAt, &summary.LastSuccessAt,
		&runID, &run.StartedAt, &run.FinishedAt, &run.Status, &run.Error, &run.ItemCount}
	if err := row.Scan(append(fields, extra...)...); err != nil {
		return err
	}

	if runID != nil {
		run.ID = *runID
		summary.LastRun = &run
	}

	if err := json.Unmarshal([]byte(feeds), &summary.FeedIDs); err != nil {
		return fmt.Errorf("decode script feeds: %w", err)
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
	rows, err := s.DB.Read.QueryContext(ctx, selectScript+scriptReadJoins+` ORDER BY scripts.name, scripts.id`)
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
