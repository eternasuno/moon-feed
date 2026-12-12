package scheduler_test

import (
	"context"
	"database/sql"
	"errors"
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
	"github.com/eternasuno/moon-feed/internal/worker"
	"github.com/eternasuno/moon-feed/internal/worker/workertest"
)

const scriptCode = `local f=ctx.feeds(); return {title=f[1].id, link="", description="", items={}}`

type pruneFunc func(context.Context) error

func (f pruneFunc) Prune(ctx context.Context) error {
	return f(ctx)
}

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

type fetchFunc func(context.Context, model.Feed) (model.FeedData, error)

func (f fetchFunc) Fetch(ctx context.Context, feed model.Feed) (model.FeedData, error) {
	return f(ctx, feed)
}

type unexpectedPageFetch struct{}

func (unexpectedPageFetch) Fetch(context.Context, model.FetchRequest) (model.FetchResponse, error) {
	return model.FetchResponse{}, errors.New("unexpected scheduler page fetch")
}

func (unexpectedPageFetch) Unblock(context.Context, model.UnblockRequest) (string, error) {
	return "", errors.New("unexpected scheduler unblock")
}

func useFeedFetcher(r *runner.Runner, feeds worker.FeedFetcher) {
	r.Engine = &worker.Client{Spawner: workertest.PipeSpawner{Deps: worker.ServeDeps{
		Clock: r.Clock,
		Fetchers: func(worker.Start) (worker.FeedFetcher, worker.PageFetcher) {
			return feeds, unexpectedPageFetch{}
		},
	}}}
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
	useFeedFetcher(r, fetchFunc(func(context.Context, model.Feed) (model.FeedData, error) {
		return model.FeedData{}, errors.New("unexpected scheduler feed fetch")
	}))

	return &scheduler.Scheduler{DB: db, Clock: fake, Runner: r, LLMCalls: pruneFunc(func(context.Context) error { return nil })}, fake
}

func insertScript(t *testing.T, s *scheduler.Scheduler, next, started *int64) (id, feedID string) {
	t.Helper()
	id, feedID = s.Runner.NewID(), s.Runner.NewID()
	now := s.Clock.Now().UnixMilli()
	exec(t, s, `INSERT INTO scripts (id, name, code, status, interval_min, created_at, updated_at)
  VALUES (?, ?, ?, 'active', ?, ?, ?)`, id, id, scriptCode, 30, now, now)
	state := "idle"
	var runID *string
	if started != nil {
		state, runID = "running", new(s.Runner.NewID())
	}

	exec(t, s, `INSERT INTO jobs (id, script_id, state, run_id, started_at, next_run_at) VALUES (?, ?, ?, ?, ?, ?)`,
		s.Runner.NewID(), id, state, runID, started, next)
	exec(t, s, `INSERT INTO feeds (id, name, url, max_items, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		feedID, feedID, "https://example.test/feed", 2, now, now)
	exec(t, s, `INSERT INTO script_feeds (id, script_id, feed_id, created_at) VALUES (?, ?, ?, ?)`,
		s.Runner.NewID(), id, feedID, now)

	return id, feedID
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
	jobState                string
	runID                   sql.NullString
}

func readState(t *testing.T, s *scheduler.Scheduler, id string) scriptState {
	t.Helper()
	var state scriptState
	err := s.DB.Read.QueryRowContext(t.Context(), `SELECT jobs.next_run_at, jobs.started_at, runs.finished_at, runs.status, coalesce(runs.error, ''), jobs.state, jobs.run_id
  FROM jobs LEFT JOIN runs ON runs.id = (SELECT id FROM runs WHERE script_id = jobs.script_id ORDER BY started_at DESC, id DESC LIMIT 1)
  WHERE jobs.script_id = ?`, id).Scan(&state.next, &state.started, &state.finished, &state.status, &state.reason, &state.jobState, &state.runID)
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
	paused, _ := insertScript(t, s, nil, &due)
	exec(t, s, `UPDATE scripts SET status = 'paused' WHERE id = ?`, paused)
	originalRun := readState(t, s, interrupted).runID
	pausedRun := readState(t, s, paused).runID
	before := readState(t, s, never)
	for range 2 {
		if err := s.Recover(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	if after := readState(t, s, never); after != before {
		t.Fatalf("untouched script: before=%+v after=%+v", before, after)
	}

	got := readState(t, s, interrupted)
	if got.jobState != "idle" || got.runID.Valid || got.started.Valid || !got.finished.Valid || got.finished.Int64 != now.UnixMilli() || !got.next.Valid || got.next.Int64 != now.Add(30*time.Minute).UnixMilli() || got.status.String != "failed" || got.reason != "interrupted by restart" {
		t.Fatalf("recovered state = %+v", got)
	}

	if got := readState(t, s, paused); got.jobState != "idle" || got.next.Valid || got.runID.Valid || got.started.Valid || got.status.String != "failed" {
		t.Fatalf("recovered paused state = %+v", got)
	}

	var scriptID, status, reason, logs string
	var started, finished int64
	var items sql.NullInt64
	err := s.DB.Read.QueryRowContext(t.Context(), `SELECT script_id, started_at, finished_at, status, error, logs, item_count
		FROM runs WHERE id = ?`, originalRun.String).Scan(&scriptID, &started, &finished, &status, &reason, &logs, &items)
	if err != nil || scriptID != interrupted || started != due || finished != now.UnixMilli() ||
		status != "failed" || reason != "interrupted by restart" || logs != "[]" || items.Valid {
		t.Fatalf("recorded run = %s %d %d %s %q %s %v, error %v", scriptID, started, finished, status, reason, logs, items, err)
	}

	var pausedHistoryID string
	if err := s.DB.Read.QueryRowContext(t.Context(), `SELECT id FROM runs WHERE script_id = ?`, paused).Scan(&pausedHistoryID); err != nil || pausedHistoryID != pausedRun.String {
		t.Fatalf("paused history ID = %s, want %s, err=%v", pausedHistoryID, pausedRun.String, err)
	}

	var count int
	if err := s.DB.Read.QueryRowContext(t.Context(), `SELECT count(*) FROM runs`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("recovery recorded %d runs, err=%v", count, err)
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
	second, secondFeed := insertScript(t, s, new(now.UnixMilli()), nil)
	first, firstFeed := insertScript(t, s, new(now.Add(-2*time.Minute).UnixMilli()), nil)
	due := now.Add(-time.Minute).UnixMilli()
	alreadyRunning, _ := insertScript(t, s, nil, &due)
	paused, _ := insertScript(t, s, &due, nil)
	postponed, _ := insertScript(t, s, &due, nil)
	// Give the paused and running jobs a due time to exercise the claim guards.
	exec(t, s, `UPDATE scripts SET status = 'paused' WHERE id = ?`, paused)
	exec(t, s, `UPDATE jobs SET next_run_at = ? WHERE script_id = ?`, due, alreadyRunning)
	before := readState(t, s, alreadyRunning)
	pausedBefore := readState(t, s, paused)
	entered, release := blockScheduledFeeds(s)
	cancel, done := startWithFullGate(t, s, fake, first)
	fake.Advance(5 * time.Minute)
	checkFirstClaim(t, s, first, second, firstFeed, entered)
	exec(t, s, `UPDATE jobs SET next_run_at = ? WHERE script_id = ?`, now.Add(time.Hour).UnixMilli(), postponed)
	postponedBefore := readState(t, s, postponed)
	<-fake.pollReady
	finishFirstRun(t, s, first, release)
	fake.Advance(5 * time.Minute)
	if got := <-entered; got != secondFeed {
		t.Fatalf("second started feed = %s, want %s", got, secondFeed)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if got := readState(t, s, second); got.next.Valid || got.finished.Valid {
		t.Fatalf("shutdown finalized second script: %+v", got)
	}

	checkUnchanged(t, s, map[string]scriptState{postponed: postponedBefore, paused: pausedBefore, alreadyRunning: before})
}

func startWithFullGate(t *testing.T, s *scheduler.Scheduler, fake pollClock, first string) (context.CancelFunc, <-chan error) {
	t.Helper()
	gate := s.Runner.Gate
	if err := gate.Acquire(t.Context()); err != nil {
		t.Fatal(err)
	}

	defer gate.Release()
	before := readState(t, s, first)
	cancel, done := start(t, s)
	<-fake.pollReady
	checkUnchanged(t, s, map[string]scriptState{first: before})

	return cancel, done
}

func checkUnchanged(t *testing.T, s *scheduler.Scheduler, scripts map[string]scriptState) {
	t.Helper()
	for id, want := range scripts {
		if got := readState(t, s, id); got != want {
			t.Fatalf("script %s changed: before=%+v after=%+v", id, want, got)
		}
	}
}

func blockScheduledFeeds(s *scheduler.Scheduler) (<-chan string, chan<- struct{}) {
	entered, release := make(chan string), make(chan struct{})
	useFeedFetcher(s.Runner, fetchFunc(func(ctx context.Context, feed model.Feed) (model.FeedData, error) {
		select {
		case entered <- feed.ID:
		case <-ctx.Done():
			return model.FeedData{}, ctx.Err()
		}

		select {
		case <-release:
			return model.FeedData{ID: feed.ID}, nil
		case <-ctx.Done():
			return model.FeedData{}, ctx.Err()
		}
	}))

	return entered, release
}

func checkFirstClaim(t *testing.T, s *scheduler.Scheduler, first, second, firstFeed string, entered <-chan string) {
	t.Helper()
	if got := <-entered; got != firstFeed {
		t.Fatalf("first started feed = %s, want %s", got, firstFeed)
	}

	if got := readState(t, s, first); got.next.Valid || !got.started.Valid {
		t.Fatalf("first script not claimed: %+v", got)
	}

	if got := readState(t, s, second); !got.next.Valid || got.started.Valid {
		t.Fatalf("second script claimed before gate released: %+v", got)
	}
}

func finishFirstRun(t *testing.T, s *scheduler.Scheduler, first string, release chan<- struct{}) {
	t.Helper()
	now := s.Clock.Now()
	release <- struct{}{}
	if err := s.Runner.Gate.Acquire(t.Context()); err != nil {
		t.Fatal(err)
	}

	s.Runner.Gate.Release()
	if got := readState(t, s, first); got.status.String != "succeeded" || got.next.Int64 != now.Add(30*time.Minute).UnixMilli() {
		t.Fatalf("first script not finished: %+v", got)
	}
}

func TestSchedulerPollsAgainOnClockTick(t *testing.T) {
	s, fake := setup(t)
	due := fake.Now().Add(time.Minute).UnixMilli()
	_, feedID := insertScript(t, s, &due, nil)
	pruned := 0
	s.LLMCalls = pruneFunc(func(context.Context) error {
		pruned++
		return nil
	})
	entered := make(chan string, 1)
	useFeedFetcher(s.Runner, fetchFunc(func(ctx context.Context, feed model.Feed) (model.FeedData, error) {
		entered <- feed.ID
		<-ctx.Done()

		return model.FeedData{}, ctx.Err()
	}))
	cancel, done := start(t, s)
	<-fake.pollReady
	if pruned != 1 {
		t.Fatalf("pruned %d times after the first poll", pruned)
	}

	select {
	case got := <-entered:
		t.Fatalf("future script started immediately: %s", got)
	default:
	}

	fake.Advance(5 * time.Minute)
	if got := <-entered; got != feedID {
		t.Fatalf("poll started feed %s, want %s", got, feedID)
	}

	<-fake.pollReady
	if pruned != 2 {
		t.Fatalf("pruned %d times after the second poll", pruned)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSchedulerReturnsRunDatabaseErrorBetweenPolls(t *testing.T) {
	s, fake := setup(t)
	now := fake.Now()
	_, firstFeed := insertScript(t, s, new(now.Add(-time.Minute).UnixMilli()), nil)
	second, _ := insertScript(t, s, new(now.UnixMilli()), nil)
	exec(t, s, `CREATE TRIGGER fail_publish BEFORE INSERT ON outputs BEGIN SELECT RAISE(ABORT, 'publish failed'); END`)
	entered, release := make(chan string, 1), make(chan struct{})
	useFeedFetcher(s.Runner, fetchFunc(func(ctx context.Context, feed model.Feed) (model.FeedData, error) {
		entered <- feed.ID
		select {
		case <-release:
			return model.FeedData{ID: feed.ID}, nil
		case <-ctx.Done():
			return model.FeedData{}, ctx.Err()
		}
	}))
	_, done := start(t, s)
	if got := <-entered; got != firstFeed {
		t.Fatalf("first started feed = %s, want %s", got, firstFeed)
	}

	<-fake.pollReady
	close(release)
	if err := <-done; err == nil || !strings.Contains(err.Error(), "publish failed") {
		t.Fatalf("scheduler error = %v", err)
	}

	if got := readState(t, s, second); !got.next.Valid || got.started.Valid {
		t.Fatalf("scheduler claimed second script after database failure: %+v", got)
	}
}

func TestSchedulerReturnsPruneError(t *testing.T) {
	s, _ := setup(t)
	failure := errors.New("pruning failed")
	s.LLMCalls = pruneFunc(func(context.Context) error { return failure })
	if err := s.Run(t.Context()); !errors.Is(err, failure) {
		t.Fatalf("scheduler error = %v, want %v", err, failure)
	}
}

func TestSchedulerUsesScriptTimeoutAndFeedDefault(t *testing.T) {
	s, fake := setup(t)
	now := fake.Now().UnixMilli()
	scriptID, feedID := insertScript(t, s, &now, nil)
	exec(t, s, `UPDATE scripts SET timeout_sec = ? WHERE id = ?`, settings.MinTimeoutSec, scriptID)
	exec(t, s, `UPDATE feeds SET max_items = NULL WHERE id = ?`, feedID)
	entered := make(chan model.Feed, 1)
	useFeedFetcher(s.Runner, fetchFunc(func(ctx context.Context, feed model.Feed) (model.FeedData, error) {
		entered <- feed
		<-ctx.Done()

		return model.FeedData{}, ctx.Err()
	}))
	cancel, done := start(t, s)
	if got := <-entered; got.ID != feedID || got.MaxItems != s.Runner.Settings.Get().DefaultMaxItems {
		t.Fatalf("claimed feed = %+v", got)
	}

	fake.Advance(time.Duration(settings.MinTimeoutSec) * time.Second)
	if err := s.Runner.Gate.Acquire(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.Runner.Gate.Release()
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if got := readState(t, s, scriptID); got.status.String != "failed" || got.reason != "run deadline exceeded" {
		t.Fatalf("script timeout result = %+v", got)
	}
}
