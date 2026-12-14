package catalog_test

import (
	"errors"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestRunNowAdvancesFutureDueTime(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	script := require[catalog.ScriptDetail](t)(svc.CreateScript(ctx, catalog.ScriptInput{Name: "P"}))
	exec(t, svc, `UPDATE jobs SET next_run_at = ? WHERE script_id = ?`, clock.Now().Add(time.Hour).UnixMilli(), script.ID)
	if err := svc.RunNow(ctx, script.ID); err != nil {
		t.Fatal(err)
	}

	assertDue(t, svc, script.ID, new(clock.Now().UnixMilli()))
}

func TestRunNowPreservesEarlierDueTime(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	script := require[catalog.ScriptDetail](t)(svc.CreateScript(ctx, catalog.ScriptInput{Name: "P"}))
	due := clock.Now().UnixMilli()
	clock.Advance(10 * time.Minute)
	if err := svc.RunNow(ctx, script.ID); err != nil {
		t.Fatal(err)
	}

	assertDue(t, svc, script.ID, &due)
}

func TestRunNowRejectsRunningScript(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	script := require[catalog.ScriptDetail](t)(svc.CreateScript(ctx, catalog.ScriptInput{Name: "P"}))
	started := clock.Now().UnixMilli()
	runID := markRunning(t, svc, script.ID, started)
	exec(t, svc, `UPDATE jobs SET last_success_at = ? WHERE script_id = ?`, started-1, script.ID)
	clock.Advance(time.Minute)
	assertRunNowConflict(t, svc.RunNow(ctx, script.ID))

	var count int
	err := svc.DB.Read.QueryRowContext(ctx, `SELECT count(*) FROM jobs WHERE script_id = ?
		AND state = 'running' AND run_id = ? AND started_at = ? AND next_run_at IS NULL
		AND last_success_at = ?`, script.ID, runID, started, started-1).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("unchanged running jobs = %d, want 1, err = %v", count, err)
	}
}

func TestRunNowRejectsPausedScript(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	script := require[catalog.ScriptDetail](t)(svc.CreateScript(ctx, catalog.ScriptInput{Name: "P", Status: new("paused")}))
	assertRunNowConflict(t, svc.RunNow(ctx, script.ID))
	assertDue(t, svc, script.ID, nil)
}

func assertRunNowConflict(t *testing.T, err error) {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != apperr.CodeConflict {
		t.Fatalf("RunNow error = %v, want conflict", err)
	}
}

func TestRunNowUnknownScript(t *testing.T) {
	svc, _ := newService(t)
	if err := svc.RunNow(t.Context(), "unknown"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("RunNow error = %v, want not found", err)
	}
}
