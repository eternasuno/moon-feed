package catalog_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestRunHistory(t *testing.T) {
	svc, _ := newService(t)
	script := require[catalog.ScriptDetail](t)(svc.CreateScript(t.Context(), catalog.ScriptInput{Name: "s"}))
	other := require[catalog.ScriptDetail](t)(svc.CreateScript(t.Context(), catalog.ScriptInput{Name: "o"}))
	if runs := require[[]catalog.RunSummary](t)(svc.ListRuns(t.Context(), script.ID)); runs == nil || len(runs) != 0 {
		t.Fatalf("initial runs = %#v, want an empty list", runs)
	}

	exec(t, svc, `INSERT INTO runs (id, script_id, started_at, finished_at, status, error, logs, item_count) VALUES
		('old', ?, 10, 20, 'succeeded', '', '["a"]', 3),
		('new', ?, 30, 40, 'failed', 'broken', '["b","c"]', NULL),
		('foreign', ?, 50, 60, 'succeeded', '', '[]', 0)`, script.ID, script.ID, other.ID)

	want := []catalog.RunSummary{
		{ID: "new", StartedAt: 30, FinishedAt: 40, Status: "failed", Error: "broken"},
		{ID: "old", StartedAt: 10, FinishedAt: 20, Status: "succeeded", ItemCount: new(3)},
	}
	if got := require[[]catalog.RunSummary](t)(svc.ListRuns(t.Context(), script.ID)); !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %+v, want %+v", got, want)
	}

	detail := require[catalog.RunDetail](t)(svc.GetRun(t.Context(), script.ID, "new"))
	if !reflect.DeepEqual(detail, catalog.RunDetail{RunSummary: want[0], Logs: []string{"b", "c"}}) {
		t.Errorf("run = %+v", detail)
	}

	if _, err := svc.GetRun(t.Context(), script.ID, "foreign"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("run of another script error = %v, want not found", err)
	}

	if _, err := svc.ListRuns(t.Context(), "missing"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("runs of a missing script error = %v, want not found", err)
	}
}
