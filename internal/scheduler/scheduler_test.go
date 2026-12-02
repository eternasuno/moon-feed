package scheduler_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

const scriptCode = `local f=ctx.feeds(); return {title=f[1].id, link="", description="", items={}}`

type pollClock struct {
	*clock.Fake
	pollReady chan struct{}
}

func (c pollClock) After(d time.Duration) <-chan time.Time {
	timer := c.Fake.After(d)
	if d == 5*time.Minute {
		c.pollReady <- struct{}{}
	}

	return timer
}

type fetchFunc func(context.Context, model.Subscription) (model.Feed, error)

func (f fetchFunc) Fetch(ctx context.Context, sub model.Subscription) (model.Feed, error) {
	return f(ctx, sub)
}

func setup(t *testing.T) (*scheduler.Scheduler, pollClock) {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	fake := pollClock{Fake: clock.NewFake(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)), pollReady: make(chan struct{}, 8)}
	newID := ids.Sequence()
	prefs, err := settings.Load(t.Context(), db, newID, "test")
	if err != nil {
		t.Fatal(err)
	}

	gate := runner.NewGate(1)
	r := &runner.Runner{DB: db, Clock: fake.Fake, NewID: newID, Settings: prefs, Gate: gate}

	return &scheduler.Scheduler{DB: db, Clock: fake, Runner: r, Gate: gate}, fake
}

func insertScript(t *testing.T, s *scheduler.Scheduler, next, started *int64) (id, subID string) {
	t.Helper()
	id, subID = s.Runner.NewID(), s.Runner.NewID()
	now := s.Clock.Now().UnixMilli()
	exec(t, s, `INSERT INTO scripts (id, name, code, interval_min, next_run_at, last_started_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, id, scriptCode, 30, next, started, now, now)
	exec(t, s, `INSERT INTO subscriptions (id, name, url, max_items, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		subID, subID, "https://example.test/feed", 2, now, now)
	exec(t, s, `INSERT INTO script_subscriptions (id, script_id, subscription_id, created_at) VALUES (?, ?, ?, ?)`,
		s.Runner.NewID(), id, subID, now)

	return id, subID
}

func exec(t *testing.T, s *scheduler.Scheduler, query string, args ...any) {
	t.Helper()
	if _, err := s.DB.Write.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

type scriptState struct {
	next, started, finished sql.NullInt64
	status                  sql.NullString
	reason                  string
}

func readState(t *testing.T, s *scheduler.Scheduler, id string) scriptState {
	t.Helper()
	var state scriptState
	err := s.DB.Read.QueryRowContext(t.Context(), `SELECT next_run_at, last_started_at, last_finished_at, last_status, last_error
		FROM scripts WHERE id = ?`, id).Scan(&state.next, &state.started, &state.finished, &state.status, &state.reason)
	if err != nil {
		t.Fatal(err)
	}

	return state
}

func TestRecoverFinishesOnlyInterruptedRuns(t *testing.T) {
	s, fake := setup(t)
	now := fake.Now()
	due := now.Add(-time.Minute).UnixMilli()
	never, _ := insertScript(t, s, &due, nil)
	interrupted, _ := insertScript(t, s, nil, &due)
	before := readState(t, s, never)
	if err := s.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}

	if after := readState(t, s, never); after != before {
		t.Fatalf("untouched script: before=%+v after=%+v", before, after)
	}

	got := readState(t, s, interrupted)
	if !got.finished.Valid || got.finished.Int64 != now.UnixMilli() || !got.next.Valid || got.next.Int64 != now.Add(30*time.Minute).UnixMilli() || got.status.String != "failed" || got.reason != "interrupted by restart" {
		t.Fatalf("recovered state = %+v", got)
	}

	var scriptID, status, reason, logs string
	var started, finished int64
	var items sql.NullInt64
	err := s.DB.Read.QueryRowContext(t.Context(), `SELECT script_id, started_at, finished_at, status, error, logs, item_count
		FROM runs`).Scan(&scriptID, &started, &finished, &status, &reason, &logs, &items)
	if err != nil || scriptID != interrupted || started != due || finished != now.UnixMilli() ||
		status != "failed" || reason != "interrupted by restart" || logs != "[]" || items.Valid {
		t.Fatalf("recorded run = %s %d %d %s %q %s %v, error %v", scriptID, started, finished, status, reason, logs, items, err)
	}
}

func start(t *testing.T, s *scheduler.Scheduler) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()

	return cancel, done
}

func TestSchedulerClaimsDueInOrderWithOneSlot(t *testing.T) {
	s, fake := setup(t)
	now := fake.Now()
	second, secondSub := insertScript(t, s, new(now.UnixMilli()), nil)
	first, firstSub := insertScript(t, s, new(now.Add(-time.Minute).UnixMilli()), nil)
	alreadyRunning, _ := insertScript(t, s, nil, new(now.Add(-time.Minute).UnixMilli()))
	before := readState(t, s, alreadyRunning)
	entered, release := make(chan string), make(chan struct{})
	s.Runner.Fetcher = fetchFunc(func(ctx context.Context, sub model.Subscription) (model.Feed, error) {
		select {
		case entered <- sub.ID:
		case <-ctx.Done():
			return model.Feed{}, ctx.Err()
		}

		select {
		case <-release:
			return model.Feed{ID: sub.ID}, nil
		case <-ctx.Done():
			return model.Feed{}, ctx.Err()
		}
	})
	cancel, done := start(t, s)
	if got := <-entered; got != firstSub {
		t.Fatalf("first started subscription = %s, want %s", got, firstSub)
	}

	if got := readState(t, s, first); got.next.Valid || !got.started.Valid {
		t.Fatalf("first script not claimed: %+v", got)
	}

	if got := readState(t, s, second); !got.next.Valid || got.started.Valid {
		t.Fatalf("second script claimed before gate released: %+v", got)
	}

	release <- struct{}{}
	if got := <-entered; got != secondSub {
		t.Fatalf("second started subscription = %s, want %s", got, secondSub)
	}

	if got := readState(t, s, first); got.status.String != "succeeded" || got.next.Int64 != now.Add(30*time.Minute).UnixMilli() {
		t.Fatalf("first script not finished: %+v", got)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if got := readState(t, s, second); got.next.Valid || got.finished.Valid {
		t.Fatalf("shutdown finalized second script: %+v", got)
	}

	if got := readState(t, s, alreadyRunning); got != before {
		t.Fatalf("already running script changed: before=%+v after=%+v", before, got)
	}
}

func TestSchedulerPollsAgainOnClockTick(t *testing.T) {
	s, fake := setup(t)
	due := fake.Now().Add(time.Minute).UnixMilli()
	_, subID := insertScript(t, s, &due, nil)
	entered := make(chan string, 1)
	s.Runner.Fetcher = fetchFunc(func(ctx context.Context, sub model.Subscription) (model.Feed, error) {
		entered <- sub.ID
		<-ctx.Done()

		return model.Feed{}, ctx.Err()
	})
	cancel, done := start(t, s)
	<-fake.pollReady
	select {
	case got := <-entered:
		t.Fatalf("future script started immediately: %s", got)
	default:
	}

	fake.Advance(5 * time.Minute)
	if got := <-entered; got != subID {
		t.Fatalf("poll started subscription %s, want %s", got, subID)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSchedulerReturnsRunDatabaseErrorWhileWaitingForGate(t *testing.T) {
	s, fake := setup(t)
	now := fake.Now()
	_, firstSub := insertScript(t, s, new(now.Add(-time.Minute).UnixMilli()), nil)
	second, _ := insertScript(t, s, new(now.UnixMilli()), nil)
	exec(t, s, `CREATE TRIGGER fail_publish BEFORE INSERT ON outputs BEGIN SELECT RAISE(ABORT, 'publish failed'); END`)
	entered, release := make(chan string, 1), make(chan struct{})
	s.Runner.Fetcher = fetchFunc(func(ctx context.Context, sub model.Subscription) (model.Feed, error) {
		entered <- sub.ID
		select {
		case <-release:
			return model.Feed{ID: sub.ID}, nil
		case <-ctx.Done():
			return model.Feed{}, ctx.Err()
		}
	})
	_, done := start(t, s)
	if got := <-entered; got != firstSub {
		t.Fatalf("first started subscription = %s, want %s", got, firstSub)
	}

	close(release)
	if err := <-done; err == nil || !strings.Contains(err.Error(), "publish failed") {
		t.Fatalf("scheduler error = %v", err)
	}

	if got := readState(t, s, second); !got.next.Valid || got.started.Valid {
		t.Fatalf("scheduler claimed second script after database failure: %+v", got)
	}
}
