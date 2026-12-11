package catalog_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestPauseAndResumeBeforeFirstRun(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	active := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Active"}))
	paused := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Paused", Status: new("paused")}))
	assertDue(t, svc, active.ID, new(clock.Now().UnixMilli()))
	assertDue(t, svc, paused.ID, nil)
	if paused.Status != "paused" || paused.State != "idle" || paused.NextRunAt != nil || paused.StartedAt != nil || paused.LastRun != nil {
		t.Fatalf("paused on creation = %+v", paused)
	}

	updated := get(svc.UpdateScript(ctx, active.ID, catalog.ScriptPatch{Status: new("paused")}))
	if updated.Status != "paused" || updated.NextRunAt != nil {
		t.Fatalf("after pause = %+v", updated)
	}

	assertDue(t, svc, active.ID, nil)
	clock.Advance(time.Minute)
	for _, script := range []catalog.ScriptDetail{active, paused} {
		updated := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Status: new("active")}))
		now := clock.Now().UnixMilli()
		if updated.Status != "active" || updated.State != "idle" || !reflect.DeepEqual(updated.NextRunAt, &now) {
			t.Errorf("after resume = %+v, want idle and due at %d", updated, now)
		}

		assertDue(t, svc, script.ID, &now)
	}
}

func TestResumeAfterNewestRun(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script", Status: new("paused")}))
	finished := clock.Now()
	recordRun(t, svc, script.ID, "succeeded", finished.Add(-10*time.Minute).UnixMilli(), finished.UnixMilli())
	recordRun(t, svc, script.ID, "failed", finished.Add(-time.Minute).UnixMilli(), finished.Add(-30*time.Second).UnixMilli())
	clock.Advance(5 * time.Minute)
	updated := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(30)}))
	if updated.NextRunAt != nil || updated.IntervalMin == nil || *updated.IntervalMin != 30 {
		t.Fatalf("paused interval edit = %+v", updated)
	}

	assertDue(t, svc, script.ID, nil)
	get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Status: new("active")}))
	assertDue(t, svc, script.ID, new(finished.Add(30*time.Minute-30*time.Second).UnixMilli()))
	get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Status: new("paused")}))
	clock.Advance(time.Hour)
	get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Status: new("active")}))
	assertDue(t, svc, script.ID, new(clock.Now().UnixMilli()))
}

func TestEditsLeaveRunningJobUntouched(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script"}))
	now := clock.Now().UnixMilli()
	runID := markRunning(t, svc, script.ID, now)
	exec(t, svc, `UPDATE jobs SET last_success_at = ? WHERE script_id = ?`, now-1, script.ID)
	exec(t, svc, `CREATE TRIGGER keep_running_job BEFORE UPDATE ON jobs
		WHEN OLD.state = 'running' BEGIN SELECT RAISE(ABORT, 'running job updated'); END`)
	steps := []struct {
		patch  catalog.ScriptPatch
		status string
	}{
		{catalog.ScriptPatch{Status: new("paused")}, "paused"},
		{catalog.ScriptPatch{IntervalMin: catalog.Some(30)}, "paused"},
		{catalog.ScriptPatch{Status: new("active")}, "active"},
		{catalog.ScriptPatch{IntervalMin: catalog.Some(45)}, "active"},
	}
	for _, step := range steps {
		updated := get(svc.UpdateScript(ctx, script.ID, step.patch))
		if updated.Status != step.status || updated.State != "running" || updated.NextRunAt != nil ||
			!reflect.DeepEqual(updated.StartedAt, &now) || !reflect.DeepEqual(updated.LastSuccessAt, new(now-1)) {
			t.Errorf("running script after patch = %+v", updated)
		}

		if step.patch.IntervalMin.Set && !reflect.DeepEqual(updated.IntervalMin, step.patch.IntervalMin.Value) {
			t.Errorf("running script after interval patch = %+v", updated)
		}
	}

	var got string
	if err := svc.DB.Read.QueryRowContext(ctx, `SELECT run_id FROM jobs WHERE script_id = ?`, script.ID).Scan(&got); err != nil || got != runID {
		t.Errorf("running job run_id = %q, want %q, err = %v", got, runID, err)
	}
}

func TestEqualEffectiveIntervalPreservesDueTime(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script"}))
	initialDue := clock.Now().UnixMilli()
	clock.Advance(time.Minute)
	cfg := svc.Settings.Get()
	cfg.DefaultIntervalMin = 90
	if err := svc.Settings.Save(ctx, cfg); err != nil {
		t.Fatal(err)
	}

	assertDue(t, svc, script.ID, &initialDue)
	get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(90)}))
	assertDue(t, svc, script.ID, &initialDue)
	get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Null[int]()}))
	assertDue(t, svc, script.ID, &initialDue)
}
