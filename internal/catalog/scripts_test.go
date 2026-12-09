package catalog_test

import (
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func TestScriptCRUD(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	list := require[[]catalog.ScriptSummary](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script", Code: "return {}"}))
	if script.ID == "" || script.Name != "Script" || script.Code != "return {}" || script.Status != "active" || script.State != "idle" ||
		script.StartedAt != nil || script.LastRun != nil || !reflect.DeepEqual(script.NextRunAt, new(clock.Now().UnixMilli())) ||
		script.IntervalMin != nil || !reflect.DeepEqual(script.LastLogs, []string{}) ||
		!reflect.DeepEqual(script.FeedIDs, []string{}) || script.AuthRequired {
		t.Fatalf("created script = %+v", script)
	}

	assertDue(t, svc, script.ID, new(clock.Now().UnixMilli()))
	if got := list(svc.ListScripts(ctx)); !reflect.DeepEqual(got, []catalog.ScriptSummary{script.ScriptSummary}) {
		t.Errorf("listed scripts = %+v", got)
	}

	feed := require[catalog.Feed](t)(svc.CreateFeed(ctx, catalog.FeedInput{Name: "Feed", URL: feedURL}))
	patch := catalog.ScriptPatch{Name: new("Renamed"), Code: new("return {title = 'updated'}"), FeedIDs: &[]string{feed.ID}}
	want := script
	want.Name, want.Code, want.FeedIDs = *patch.Name, *patch.Code, *patch.FeedIDs
	if got := get(svc.UpdateScript(ctx, script.ID, patch)); !reflect.DeepEqual(got, want) {
		t.Errorf("updated script = %+v, want %+v", got, want)
	}

	if got := get(svc.GetScript(ctx, script.ID)); !reflect.DeepEqual(got, want) {
		t.Errorf("script detail = %+v, want %+v", got, want)
	}

	cleared := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{FeedIDs: &[]string{}}))
	if cleared.FeedIDs == nil || len(cleared.FeedIDs) != 0 {
		t.Errorf("cleared selections = %#v", cleared.FeedIDs)
	}

	assertScriptDeleted(t, svc, script.ID)
}

func TestScriptAuthRequired(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	list := require[[]catalog.ScriptSummary](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Protected", AuthRequired: new(true)}))
	if !script.AuthRequired {
		t.Error("created script has auth_required false, want true")
	}

	if got := get(svc.GetScript(ctx, script.ID)); !got.AuthRequired {
		t.Error("script detail has auth_required false, want true")
	}

	if got := list(svc.ListScripts(ctx)); len(got) != 1 || got[0].ID != script.ID || !got[0].AuthRequired {
		t.Errorf("listed scripts = %+v, want script %s with auth_required true", got, script.ID)
	}

	updated := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Name: new("Renamed")}))
	if !updated.AuthRequired {
		t.Error("patch omitting auth_required cleared it")
	}

	clock.Advance(time.Minute)
	updated = get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{AuthRequired: new(false)}))
	if updated.AuthRequired {
		t.Error("patch setting auth_required false left it true")
	}

	if got := get(svc.GetScript(ctx, script.ID)); got.AuthRequired {
		t.Error("script detail after clearing auth_required still has it true")
	}

	assertDue(t, svc, script.ID, script.NextRunAt)
}

func assertScriptDeleted(t *testing.T, svc *catalog.Service, id string) {
	t.Helper()
	ctx := t.Context()
	if err := svc.DeleteScript(ctx, id); err != nil {
		t.Fatal(err)
	}

	_, err := svc.GetScript(ctx, id)
	assertMissing(t, err)
	_, err = svc.UpdateScript(ctx, id, catalog.ScriptPatch{})
	assertMissing(t, err)
	assertMissing(t, svc.DeleteScript(ctx, id))
	if got := require[[]catalog.ScriptSummary](t)(svc.ListScripts(ctx)); got == nil || len(got) != 0 {
		t.Errorf("list after delete = %#v, want empty array", got)
	}
}

func TestScriptValidationAndRollback(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	const syntaxMessage = "script:4: unexpected symbol"
	svc.Compiler = compilerFunc(func(code string) error {
		if code == "broken" {
			return errors.New(syntaxMessage)
		}

		return nil
	})
	_, err := svc.CreateScript(ctx, catalog.ScriptInput{Code: "broken"})
	assertValidation(t, err, "code", syntaxMessage)
	_, err = svc.CreateScript(ctx, catalog.ScriptInput{Name: "  "})
	assertValidation(t, err, "name", "")
	_, err = svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script", IntervalMin: new(settings.MinIntervalMin - 1)})
	assertValidation(t, err, "interval_min", "")
	feed := require[catalog.Feed](t)(svc.CreateFeed(ctx, catalog.FeedInput{URL: feedURL}))
	_, err = svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script", FeedIDs: []string{feed.ID, "missing"}})
	assertValidation(t, err, "feed_ids", `unknown feed "missing"`)
	if got := require[[]catalog.ScriptSummary](t)(svc.ListScripts(ctx)); len(got) != 0 {
		t.Fatalf("rejected creates persisted scripts: %+v", got)
	}

	get := require[catalog.ScriptDetail](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Original", Code: "return {}", FeedIDs: []string{feed.ID}}))
	_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Code: new("broken"), IntervalMin: catalog.Some(0)})
	assertValidation(t, err, "code", syntaxMessage)
	_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(settings.MinIntervalMin - 1)})
	assertValidation(t, err, "interval_min", "")
	_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Name: new("Unsaved"), FeedIDs: &[]string{"missing"}})
	assertValidation(t, err, "feed_ids", `unknown feed "missing"`)
	if got := get(svc.GetScript(ctx, script.ID)); !reflect.DeepEqual(got, script) {
		t.Errorf("script after rejected patches = %+v, want %+v", got, script)
	}
}

func TestChangingScriptInterval(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	finished := clock.Now()
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script"}))
	recordRun(t, svc, script.ID, "succeeded", finished.Add(-time.Minute).UnixMilli(), finished.UnixMilli())
	exec(t, svc, `UPDATE jobs SET next_run_at = ? WHERE script_id = ?`, finished.Add(time.Hour).UnixMilli(), script.ID)
	clock.Advance(10 * time.Minute)
	updated := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(30)}))
	assertDue(t, svc, script.ID, new(finished.Add(30*time.Minute).UnixMilli()))
	if *updated.IntervalMin != 30 || updated.LastRun == nil || updated.LastRun.Status != "succeeded" {
		t.Errorf("idle script = %+v", updated)
	}

	clock.Advance(10 * time.Minute)
	get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(15)}))
	assertDue(t, svc, script.ID, new(clock.Now().UnixMilli()))

	markRunning(t, svc, script.ID, clock.Now().UnixMilli())
	updated = get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(45)}))
	assertDue(t, svc, script.ID, nil)
	if *updated.IntervalMin != 45 || updated.State != "running" {
		t.Errorf("running script = %+v", updated)
	}
}

func TestChangingIntervalBeforeFirstRun(t *testing.T) {
	svc, clock := newService(t)
	get := require[catalog.ScriptDetail](t)
	script := get(svc.CreateScript(t.Context(), catalog.ScriptInput{Name: "Script"}))
	clock.Advance(time.Minute)
	get(svc.UpdateScript(t.Context(), script.ID, catalog.ScriptPatch{Name: new("Renamed")}))
	assertDue(t, svc, script.ID, new(clock.Now().Add(-time.Minute).UnixMilli()))
	get(svc.UpdateScript(t.Context(), script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(30)}))
	assertDue(t, svc, script.ID, new(clock.Now().UnixMilli()))
}

func assertDue(t *testing.T, svc *catalog.Service, id string, want *int64) {
	t.Helper()
	var got *int64
	if err := svc.DB.Read.QueryRowContext(t.Context(), `SELECT next_run_at FROM jobs WHERE script_id = ?`, id).Scan(&got); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("next_run_at = %v, want %v", sql.NullInt64{Int64: dereference(got), Valid: got != nil},
			sql.NullInt64{Int64: dereference(want), Valid: want != nil})
	}
}

func dereference(value *int64) int64 {
	if value != nil {
		return *value
	}

	return 0
}

func TestScriptRunDetailsAndCacheLifecycle(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script"}))
	now := clock.Now().UnixMilli()
	recordRun(t, svc, script.ID, "succeeded", now-2, now-1)
	exec(t, svc, `INSERT INTO runs (id, script_id, started_at, finished_at, status, error, logs, item_count) VALUES
		('older-tie', ?, ?, ?, 'succeeded', '', '[]', NULL),
		('run', ?, ?, ?, 'failed', 'bad run', '["first", "second"]', 0)`, script.ID, now, now, script.ID, now, now)
	exec(t, svc, `UPDATE jobs SET last_success_at = ? WHERE script_id = ?`, now-1, script.ID)
	exec(t, svc, `INSERT INTO cache_entries (id, script_id, key, value, size_bytes, last_run_id, created_at)
		VALUES (?, ?, 'k', '42', 2, 'run', ?)`, svc.NewID(), script.ID, now)
	exec(t, svc, `INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, '<rss/>', 'etag', ?)`, svc.NewID(), script.ID, now)

	updated := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Code: new("return {} changed")}))
	want := script.ScriptSummary
	want.LastRun = &catalog.RunSummary{ID: "run", StartedAt: now, FinishedAt: now, Status: "failed", Error: "bad run", ItemCount: new(0)}
	want.LastSuccessAt = new(now - 1)
	if !reflect.DeepEqual(updated.ScriptSummary, want) || !slices.Equal(updated.LastLogs, []string{"first", "second"}) {
		t.Errorf("run details after edit = %+v", updated)
	}

	if got := get(svc.GetScript(ctx, script.ID)); !reflect.DeepEqual(got, updated) {
		t.Errorf("get after edit = %+v, want %+v", got, updated)
	}

	if got := require[[]catalog.ScriptSummary](t)(svc.ListScripts(ctx)); !reflect.DeepEqual(got, []catalog.ScriptSummary{want}) {
		t.Errorf("list after edit = %+v", got)
	}

	assertScriptCacheLifecycle(t, svc, script.ID)
}

func assertScriptCacheLifecycle(t *testing.T, svc *catalog.Service, id string) {
	t.Helper()
	ctx := t.Context()
	var value string
	if err := svc.DB.Read.QueryRowContext(ctx, `SELECT value FROM cache_entries WHERE script_id = ?`, id).Scan(&value); err != nil || value != "42" {
		t.Errorf("cache after edit = %q, err = %v", value, err)
	}

	if err := svc.DeleteScript(ctx, id); err != nil {
		t.Fatal(err)
	}

	var remaining int
	if err := svc.DB.Read.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM cache_entries WHERE script_id = ?) +
		(SELECT COUNT(*) FROM outputs WHERE script_id = ?) +
		(SELECT COUNT(*) FROM jobs WHERE script_id = ?)`, id, id, id).Scan(&remaining); err != nil || remaining != 0 {
		t.Errorf("cache, outputs and jobs after delete = %d, err = %v", remaining, err)
	}
}
