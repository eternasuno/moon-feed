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
	stats := require[catalog.Stats](t)
	if got := stats(svc.Stats(t.Context())); got != (catalog.Stats{}) {
		t.Fatalf("initial stats = %+v", got)
	}

	sub := require[catalog.Subscription](t)
	sub(svc.CreateSubscription(t.Context(), catalog.SubscriptionInput{URL: feedURL}))
	sub(svc.CreateSubscription(t.Context(), catalog.SubscriptionInput{URL: feedURL}))
	create := func(name string) string {
		return require[catalog.ScriptDetail](t)(svc.CreateScript(t.Context(), catalog.ScriptInput{Name: name})).ID
	}
	succeeded := create("Succeeded and running")
	failed := create("Failed")
	retrying := create("Failed and running")
	create("Never")
	create("NULL schedule without a start")
	now := clock.Now().UnixMilli()
	exec(t, svc, `UPDATE scripts SET last_status = 'succeeded', last_finished_at = ?,
		next_run_at = NULL, last_started_at = ? WHERE id = ?`, now, now, succeeded)
	exec(t, svc, `UPDATE scripts SET last_status = 'failed', last_finished_at = ?, last_started_at = ?
		WHERE id = ?`, now, now, failed)
	exec(t, svc, `UPDATE scripts SET last_status = 'failed', last_finished_at = ?,
		next_run_at = NULL, last_started_at = ? WHERE id = ?`, now, now, retrying)
	exec(t, svc, `UPDATE scripts SET next_run_at = NULL WHERE name = 'NULL schedule without a start'`)
	today := clock.Now().UTC()
	exec(t, svc, `INSERT INTO llm_usage (id, day, tokens) VALUES ('u1', ?, 120), ('u2', ?, 999)`,
		today.Format(time.DateOnly), today.AddDate(0, 0, -1).Format(time.DateOnly))
	cfg := svc.Settings.Get()
	cfg.LLMDailyTokenLimit = 5000
	if err := svc.Settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	want := catalog.Stats{
		Scripts: catalog.ScriptCounts{Total: 5, Succeeded: 1, Failed: 1}, Subscriptions: 2, Running: 2,
		LLM: catalog.LLMUsage{TokensToday: 120, DailyLimit: 5000},
	}
	if got := stats(svc.Stats(t.Context())); got != want {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
}
