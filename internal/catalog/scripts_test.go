package catalog_test

import (
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestScriptCRUD(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	list := require[[]catalog.ScriptSummary](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script", Code: "return {}"}))
	if script.ID == "" || script.Name != "Script" || script.Code != "return {}" || script.Status != "never" ||
		script.IntervalMin != nil || !reflect.DeepEqual(script.LastLogs, []string{}) ||
		!reflect.DeepEqual(script.SubscriptionIDs, []string{}) {
		t.Fatalf("created script = %+v", script)
	}

	assertDue(t, svc, script.ID, new(clock.Now().UnixMilli()))
	if got := list(svc.ListScripts(ctx)); !reflect.DeepEqual(got, []catalog.ScriptSummary{script.ScriptSummary}) {
		t.Errorf("listed scripts = %+v", got)
	}

	sub := require[catalog.Subscription](t)(svc.CreateSubscription(ctx, catalog.SubscriptionInput{Name: "Feed", URL: feedURL}))
	patch := catalog.ScriptPatch{Name: new("Renamed"), Code: new("return {title = 'updated'}"), SubscriptionIDs: &[]string{sub.ID}}
	want := script
	want.Name, want.Code, want.SubscriptionIDs = *patch.Name, *patch.Code, *patch.SubscriptionIDs
	if got := get(svc.UpdateScript(ctx, script.ID, patch)); !reflect.DeepEqual(got, want) {
		t.Errorf("updated script = %+v, want %+v", got, want)
	}

	if got := get(svc.GetScript(ctx, script.ID)); !reflect.DeepEqual(got, want) {
		t.Errorf("script detail = %+v, want %+v", got, want)
	}

	cleared := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{SubscriptionIDs: &[]string{}}))
	if cleared.SubscriptionIDs == nil || len(cleared.SubscriptionIDs) != 0 {
		t.Errorf("cleared selections = %#v", cleared.SubscriptionIDs)
	}

	if err := svc.DeleteScript(ctx, script.ID); err != nil {
		t.Fatal(err)
	}

	_, err := svc.GetScript(ctx, script.ID)
	assertMissing(t, err)
	_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{})
	assertMissing(t, err)
	assertMissing(t, svc.DeleteScript(ctx, script.ID))
	if got := list(svc.ListScripts(ctx)); got == nil || len(got) != 0 {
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
	_, err = svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script", IntervalMin: new(svc.Settings.Get().MinIntervalMin - 1)})
	assertValidation(t, err, "interval_min", "")
	sub := require[catalog.Subscription](t)(svc.CreateSubscription(ctx, catalog.SubscriptionInput{URL: feedURL}))
	_, err = svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script", SubscriptionIDs: []string{sub.ID, "missing"}})
	assertValidation(t, err, "subscription_ids", `unknown subscription "missing"`)
	if got := require[[]catalog.ScriptSummary](t)(svc.ListScripts(ctx)); len(got) != 0 {
		t.Fatalf("rejected creates persisted scripts: %+v", got)
	}

	get := require[catalog.ScriptDetail](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Original", Code: "return {}", SubscriptionIDs: []string{sub.ID}}))
	_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Code: new("broken"), IntervalMin: catalog.Some(0)})
	assertValidation(t, err, "code", syntaxMessage)
	_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(svc.Settings.Get().MinIntervalMin - 1)})
	assertValidation(t, err, "interval_min", "")
	_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Name: new("Unsaved"), SubscriptionIDs: &[]string{"missing"}})
	assertValidation(t, err, "subscription_ids", `unknown subscription "missing"`)
	if got := get(svc.GetScript(ctx, script.ID)); !reflect.DeepEqual(got, script) {
		t.Errorf("script after rejected patches = %+v, want %+v", got, script)
	}
}

func TestRejectsOversizedScriptInterval(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	oversized := new(525601)
	_, err := svc.CreateScript(ctx, catalog.ScriptInput{Name: "Too long", IntervalMin: oversized})
	assertValidation(t, err, "interval_min", "")

	script := require[catalog.ScriptDetail](t)(svc.CreateScript(ctx, catalog.ScriptInput{
		Name: "One year", IntervalMin: new(525600),
	}))
	_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(*oversized)})
	assertValidation(t, err, "interval_min", "")
}

func TestChangingScriptInterval(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	finished := clock.Now()
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script"}))
	exec(t, svc, `UPDATE scripts SET last_finished_at = ?, last_status = 'succeeded', next_run_at = ? WHERE id = ?`,
		finished.UnixMilli(), finished.Add(time.Hour).UnixMilli(), script.ID)
	clock.Advance(10 * time.Minute)
	updated := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(30)}))
	assertDue(t, svc, script.ID, new(finished.Add(30*time.Minute).UnixMilli()))
	if *updated.IntervalMin != 30 || updated.Status != "succeeded" {
		t.Errorf("idle script = %+v", updated)
	}

	clock.Advance(10 * time.Minute)
	get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(15)}))
	assertDue(t, svc, script.ID, new(clock.Now().UnixMilli()))

	exec(t, svc, `UPDATE scripts SET next_run_at = NULL, last_started_at = ? WHERE id = ?`, clock.Now().UnixMilli(), script.ID)
	updated = get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{IntervalMin: catalog.Some(45)}))
	assertDue(t, svc, script.ID, nil)
	if *updated.IntervalMin != 45 || updated.Status != "running" {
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
	if err := svc.DB.Read.QueryRowContext(t.Context(), `SELECT next_run_at FROM scripts WHERE id = ?`, id).Scan(&got); err != nil {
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
	exec(t, svc, `UPDATE scripts SET last_started_at = ?, last_finished_at = ?, last_success_at = ?, last_status = 'failed',
		last_error = 'bad run', last_logs = '["first", "second"]' WHERE id = ?`, now, now, now-1, script.ID)
	exec(t, svc, `INSERT INTO cache_entries (id, script_id, key, value, size, last_run_id, created_at)
		VALUES (?, ?, 'k', '42', 2, 'run', ?)`, svc.NewID(), script.ID, now)
	exec(t, svc, `INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, '<rss/>', 'etag', ?)`, svc.NewID(), script.ID, now)

	updated := get(svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Code: new("return {} changed")}))
	want := script.ScriptSummary
	want.Status, want.LastError = "failed", "bad run"
	want.LastStartedAt, want.LastFinishedAt, want.LastSuccessAt = &now, &now, new(now-1)
	if !reflect.DeepEqual(updated.ScriptSummary, want) || !slices.Equal(updated.LastLogs, []string{"first", "second"}) {
		t.Errorf("run details after edit = %+v", updated)
	}

	var value string
	if err := svc.DB.Read.QueryRowContext(ctx, `SELECT value FROM cache_entries WHERE script_id = ?`, script.ID).Scan(&value); err != nil || value != "42" {
		t.Errorf("cache after edit = %q, err = %v", value, err)
	}

	if err := svc.DeleteScript(ctx, script.ID); err != nil {
		t.Fatal(err)
	}

	var remaining int
	if err := svc.DB.Read.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM cache_entries WHERE script_id = ?) +
		(SELECT COUNT(*) FROM outputs WHERE script_id = ?)`, script.ID, script.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Errorf("cache and outputs after delete = %d, err = %v", remaining, err)
	}
}
