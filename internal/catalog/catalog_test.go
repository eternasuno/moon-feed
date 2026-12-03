package catalog_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

const feedURL = "https://example.test/feed"

type compilerFunc func(string) error

func (f compilerFunc) Check(code string) error { return f(code) }

type checkerFunc func(context.Context, string) (string, error)

func (f checkerFunc) Check(ctx context.Context, url string) (string, error) { return f(ctx, url) }

func newService(t *testing.T) (*catalog.Service, *clock.Fake) {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	newID := ids.Sequence()
	cfg, err := settings.Load(t.Context(), db, newID, "test")
	if err != nil {
		t.Fatal(err)
	}

	fakeClock := clock.NewFake(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	svc := &catalog.Service{
		DB: db, Clock: fakeClock, NewID: newID, Settings: cfg,
		Compiler: compilerFunc(func(string) error { return nil }),
		Checker:  checkerFunc(func(context.Context, string) (string, error) { return "Upstream title", nil }),
	}

	return svc, fakeClock
}

func require[TestValue any](t *testing.T) func(TestValue, error) TestValue {
	t.Helper()

	return func(value TestValue, err error) TestValue {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}

		return value
	}
}

func assertValidation(t *testing.T, err error, field, message string) {
	t.Helper()
	var validation *apperr.Error
	if !errors.As(err, &validation) || validation.Code != apperr.CodeValidation || validation.Field != field {
		t.Fatalf("error = %v, want validation on %s", err, field)
	}

	if message != "" && validation.Message != message {
		t.Errorf("message = %q, want %q", validation.Message, message)
	}
}

func assertMissing(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("error = %v, want not found", err)
	}
}

func exec(t *testing.T, svc *catalog.Service, query string, args ...any) {
	t.Helper()
	if _, err := svc.DB.Write.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestStats(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	stats := require[catalog.Stats](t)
	if got := stats(svc.Stats(ctx)); got != (catalog.Stats{}) {
		t.Fatalf("initial stats = %+v", got)
	}

	feed := require[catalog.Feed](t)
	feed(svc.CreateFeed(ctx, catalog.FeedInput{URL: feedURL}))
	feed(svc.CreateFeed(ctx, catalog.FeedInput{URL: feedURL}))
	create := require[catalog.ScriptDetail](t)
	succeeded := create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Succeeded and running"})).ID
	failed := create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Failed"})).ID
	retrying := create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Failed and running", Status: new("paused")})).ID
	create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Never"}))
	create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Paused without a run", Status: new("paused")}))
	now := clock.Now().UnixMilli()
	recordRun(t, svc, succeeded, "failed", now-10, now-9)
	recordRun(t, svc, succeeded, "succeeded", now-8, now-7)
	recordRun(t, svc, failed, "failed", now-6, now-5)
	recordRun(t, svc, retrying, "failed", now-4, now-3)
	markRunning(t, svc, succeeded, now)
	markRunning(t, svc, retrying, now)
	seedLLMStats(t, svc, clock.Now())

	want := catalog.Stats{
		Scripts: catalog.ScriptCounts{Total: 5, Active: 3, Paused: 2, Succeeded: 1, Failed: 2}, Feeds: 2, Running: 2,
		LLM: catalog.LLMUsage{TokensToday: 120, DailyLimit: 5000},
	}
	if got := stats(svc.Stats(ctx)); got != want {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
}

func seedLLMStats(t *testing.T, svc *catalog.Service, now time.Time) {
	t.Helper()
	midnight := now.UTC().Truncate(24 * time.Hour)
	exec(t, svc, `INSERT INTO llm_calls (id, model, status, error, input_tokens, output_tokens, called_at) VALUES
		('before', 'test', 'succeeded', '', 999, 0, ?),
		('start', 'test', 'succeeded', '', 40, 20, ?),
		('unknown', 'test', 'failed', 'no usage', NULL, NULL, ?),
		('end', 'test', 'failed', 'with usage', NULL, 60, ?),
		('after', 'test', 'succeeded', '', 999, 0, ?)`, midnight.UnixMilli()-1, midnight.UnixMilli(),
		now.UnixMilli(), midnight.AddDate(0, 0, 1).UnixMilli()-1, midnight.AddDate(0, 0, 1).UnixMilli())
	cfg := svc.Settings.Get()
	cfg.LLMDailyTokenLimit = 5000
	if err := svc.Settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
}

func recordRun(t *testing.T, svc *catalog.Service, scriptID, status string, startedAt, finishedAt int64) {
	t.Helper()
	exec(t, svc, `INSERT INTO runs (id, script_id, started_at, finished_at, status, error, logs)
		VALUES (?, ?, ?, ?, ?, '', '[]')`, svc.NewID(), scriptID, startedAt, finishedAt, status)
}

func markRunning(t *testing.T, svc *catalog.Service, scriptID string, startedAt int64) string {
	t.Helper()
	runID := svc.NewID()
	exec(t, svc, `UPDATE jobs SET state = 'running', started_at = ?, run_id = ?, next_run_at = NULL WHERE script_id = ?`,
		startedAt, runID, scriptID)

	return runID
}
