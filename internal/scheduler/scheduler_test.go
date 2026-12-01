package scheduler_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
)

const fetchInterval = time.Hour

func TestFetchDueDispatchesAndReschedules(t *testing.T) {
	reader := &fakeReader{read: success}
	s, c, _ := newScheduler(t, reader)
	var dispatched atomic.Int32
	s.OnDispatch = func() { dispatched.Add(1) }
	f := createFeed(t, s.Repo, "due")

	fetchDue(t, s)
	got := getFeed(t, s.Repo, f.ID)
	if got.Processing != 1 || dispatched.Load() != 1 {
		t.Fatalf("processing jobs = %d, dispatch calls = %d, want 1 each", got.Processing, dispatched.Load())
	}

	wantNext := c.Now().Add(fetchInterval).UnixMilli()
	if got.State.NextFetchAt != wantNext {
		t.Fatalf("next fetch = %d, want %d", got.State.NextFetchAt, wantNext)
	}

	fetchDue(t, s)
	if got := reader.calls.Load(); got != 1 {
		t.Fatalf("reads before interval = %d, want 1", got)
	}

	c.Advance(fetchInterval)
	fetchDue(t, s)
	if got := reader.calls.Load(); got != 2 {
		t.Fatalf("reads at interval = %d, want 2", got)
	}

	if got := dispatched.Load(); got != 1 {
		t.Fatalf("dispatch calls after refetch = %d, want 1", got)
	}
}

func TestFetchDueLimitsConcurrentReads(t *testing.T) {
	started := make(chan struct{}, 6)
	release := make(chan struct{})
	var active, peak atomic.Int32
	reader := &fakeReader{read: func(ctx context.Context, src source.Source) (source.Result, error) {
		current := active.Add(1)
		defer active.Add(-1)
		for previous := peak.Load(); current > previous; previous = peak.Load() {
			if peak.CompareAndSwap(previous, current) {
				break
			}
		}

		started <- struct{}{}
		return readAfterRelease(ctx, src, release)
	}}
	s, _, _ := newScheduler(t, reader)
	for i := range 6 {
		createFeed(t, s.Repo, fmt.Sprintf("feed-%d", i))
	}

	finished := startFetchDue(t, s)
	for range 4 {
		<-started
	}

	for range 2 {
		release <- struct{}{}
		<-started
	}

	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}

	if got := peak.Load(); got != 4 {
		t.Errorf("peak concurrent reads = %d, want 4", got)
	}
}

func TestFetchDueRechecksQueuedFeedsAfterSlotOpens(t *testing.T) {
	started := make(chan source.Source, 6)
	release := make(chan struct{})
	reader := &fakeReader{read: func(ctx context.Context, src source.Source) (source.Result, error) {
		started <- src

		return readAfterRelease(ctx, src, release)
	}}
	s, c, _ := newScheduler(t, reader)
	feeds := make(map[source.Source]feed.Feed)
	for i := range 6 {
		f := createFeed(t, s.Repo, fmt.Sprintf("queued-%d", i))
		feeds[f.Source] = f
	}

	finished := startFetchDue(t, s)
	for range 4 {
		delete(feeds, <-started)
	}

	var newSource source.Source
	for src, f := range feeds {
		if newSource.Value == "" {
			newSource = src
			newSource.Value += "-edited"
			if _, err := s.Repo.DB.Write.ExecContext(t.Context(), `UPDATE feed_sources SET value = ? WHERE feed_id = ?`, newSource.Value, f.ID); err != nil {
				t.Error(err)
			}
		} else if _, err := s.Repo.DB.Write.ExecContext(t.Context(), `UPDATE feed_state SET next_fetch_at = ? WHERE feed_id = ?`, c.Now().Add(fetchInterval).UnixMilli(), f.ID); err != nil {
			t.Error(err)
		}
	}

	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}

	if got := reader.calls.Load(); got != 5 {
		t.Fatalf("upstream calls = %d, want 5", got)
	}

	assertRead(t, started, newSource)
}

func TestSchedulerLoopWakesOnTimerAndNotify(t *testing.T) {
	read := make(chan source.Source, 4)
	reader := &fakeReader{read: func(ctx context.Context, src source.Source) (source.Result, error) {
		read <- src
		return success(ctx, src)
	}}
	s, c, _ := newScheduler(t, reader)
	loopClock := &observedClock{Fake: c, waits: make(chan time.Duration, 4)}
	s.Clock = loopClock
	first := createFeed(t, s.Repo, "on-start")
	ctx, cancel := context.WithCancel(t.Context())
	s.Start(ctx)
	t.Cleanup(func() {
		cancel()
		s.Wait()
	})
	assertRead(t, read, first.Source)
	if wait := <-loopClock.waits; wait != 30*time.Second {
		t.Fatalf("loop wait = %v, want 30s", wait)
	}

	second := createFeed(t, s.Repo, "on-timer")
	c.Advance(30 * time.Second)
	assertRead(t, read, second.Source)
	<-loopClock.waits

	third := createFeed(t, s.Repo, "on-notify")
	s.Notify()
	assertRead(t, read, third.Source)
	cancel()
	s.Wait()
}

func TestSchedulerLoopBacksOffPersistenceErrorsPerFeed(t *testing.T) {
	read := make(chan source.Source, 4)
	reader := &fakeReader{read: func(ctx context.Context, src source.Source) (source.Result, error) {
		read <- src

		return success(ctx, src)
	}}
	s, c, _ := newScheduler(t, reader)
	loopClock := &observedClock{Fake: c, waits: make(chan time.Duration, 4)}
	s.Clock = loopClock
	first := createFeed(t, s.Repo, "write-fails")
	if _, err := s.Repo.DB.Write.ExecContext(t.Context(), `CREATE TRIGGER reject_fetch BEFORE UPDATE ON feed_state
		BEGIN SELECT RAISE(ABORT, 'test write failure'); END`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	s.Start(ctx)
	t.Cleanup(func() {
		cancel()
		s.Wait()
	})
	assertRead(t, read, first.Source)
	wait := <-loopClock.waits
	if wait <= 0 || wait > 30*time.Second {
		t.Fatalf("persistence retry wait = %v, want a positive bounded delay", wait)
	}

	if _, err := s.Repo.DB.Write.ExecContext(t.Context(), `DROP TRIGGER reject_fetch`); err != nil {
		t.Fatal(err)
	}

	second := createFeed(t, s.Repo, "healthy")
	s.Notify()
	assertRead(t, read, second.Source)
	<-loopClock.waits
	if got := reader.calls.Load(); got != 2 {
		t.Fatalf("upstream calls before retry = %d, want 2", got)
	}

	c.Advance(wait)
	assertRead(t, read, first.Source)
	<-loopClock.waits
	if got := getFeed(t, s.Repo, first.ID).State.LastSuccessAt; got == nil {
		t.Fatal("retry did not commit")
	}
}

func TestFetchDueUsesPersistedGlobalDefaults(t *testing.T) {
	reader := &fakeReader{}
	s, c, prefs := newScheduler(t, reader)
	initial := prefs.Get()
	initial.Global.DefaultRetention = 1
	if err := prefs.Save(t.Context(), initial); err != nil {
		t.Fatal(err)
	}

	current := prefs.Get()
	current.Global.DefaultRetention = 2
	current.Global.DefaultFetchIntervalMin = 90
	reader.read = func(ctx context.Context, _ source.Source) (source.Result, error) {
		if err := prefs.Save(ctx, current); err != nil {
			t.Error(err)
		}

		return source.Result{Entries: []source.Entry{source.NewEntry(item.Item{Title: "first"}), source.NewEntry(item.Item{Title: "second"})}}, nil
	}
	f := createFeed(t, s.Repo, "current-defaults")
	fetchDue(t, s)
	if got := len(trackedItems(t, s.Repo, f.ID)); got != 2 {
		t.Errorf("retained items = %d, want 2", got)
	}

	want := c.Now().Add(90 * time.Minute).UnixMilli()
	if got := getFeed(t, s.Repo, f.ID).State.NextFetchAt; got != want {
		t.Errorf("next fetch = %d, want %d", got, want)
	}
}

func TestFetchDueAppliesRetentionEditDuringRead(t *testing.T) {
	reader := &fakeReader{read: success}
	s, c, prefs := newScheduler(t, reader)
	f := createFeed(t, s.Repo, "retention-edit")
	fetchDue(t, s)
	c.Advance(fetchInterval)
	reader.read = func(ctx context.Context, _ source.Source) (source.Result, error) {
		in := f.Input
		in.Options.MaxItems = new(1)
		if _, err := s.Repo.Update(ctx, f.ID, in, prefs.Get().Global); err != nil {
			t.Error(err)
		}

		return source.Result{Entries: []source.Entry{source.NewEntry(item.Item{Title: "new"}), source.NewEntry(item.Item{Title: "excess"})}}, nil
	}
	fetchDue(t, s)
	if items := trackedItems(t, s.Repo, f.ID); len(items) != 1 {
		t.Errorf("tracked items after retention edit = %d, want 1", len(items))
	}

	if got, want := getFeed(t, s.Repo, f.ID).State.LastSuccessAt, c.Now().UnixMilli(); got == nil || *got != want {
		t.Errorf("refetch did not record success at %d", want)
	}
}

func TestFetchDueDiscardsResultAfterIntervalEdit(t *testing.T) {
	for _, readErr := range []error{nil, errors.New("upstream unavailable")} {
		name := "success"
		if readErr != nil {
			name = "failure"
		}

		t.Run(name, func(t *testing.T) {
			reader := &fakeReader{read: success}
			s, c, prefs := newScheduler(t, reader)
			f := createFeed(t, s.Repo, "interval-edit")
			fetchDue(t, s)
			c.Advance(fetchInterval)
			reader.read = func(ctx context.Context, src source.Source) (source.Result, error) {
				in := f.Input
				in.Options.FetchIntervalMin = new(120)
				if _, err := s.Repo.Update(ctx, f.ID, in, prefs.Get().Global); err != nil {
					t.Error(err)
				}

				return source.Result{Entries: []source.Entry{source.NewEntry(item.Item{Title: "stale"})}}, readErr
			}
			before := getFeed(t, s.Repo, f.ID).State
			items := trackedItems(t, s.Repo, f.ID)
			fetchDue(t, s)
			before.NextFetchAt = c.Now().Add(fetchInterval).UnixMilli()
			if got := getFeed(t, s.Repo, f.ID).State; !reflect.DeepEqual(got, before) {
				t.Errorf("state after edit = %+v, want %+v", got, before)
			}

			if got := trackedItems(t, s.Repo, f.ID); !reflect.DeepEqual(got, items) {
				t.Errorf("tracked items after edit = %+v, want %+v", got, items)
			}
		})
	}
}

type fakeReader struct {
	calls atomic.Int32
	read  func(context.Context, source.Source) (source.Result, error)
}

func (r *fakeReader) Read(ctx context.Context, src source.Source) (source.Result, error) {
	r.calls.Add(1)

	return r.read(ctx, src)
}

func success(context.Context, source.Source) (source.Result, error) {
	return source.Result{Entries: []source.Entry{source.NewEntry(item.Item{Title: "entry"})}}, nil
}

func readAfterRelease(ctx context.Context, src source.Source, release <-chan struct{}) (source.Result, error) {
	select {
	case <-ctx.Done():
		return source.Result{}, ctx.Err()
	case <-release:
		return success(ctx, src)
	}
}

type observedClock struct {
	*clock.Fake
	waits chan time.Duration
}

func (c *observedClock) After(wait time.Duration) <-chan time.Time {
	timer := c.Fake.After(wait)
	c.waits <- wait

	return timer
}

func newScheduler(t *testing.T, reader scheduler.SourceReader) (*scheduler.Scheduler, *clock.Fake, *settings.Service) {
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
	c := clock.NewFake(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC))
	newID := ids.Sequence()
	prefs, err := settings.Load(t.Context(), db, c, newID, "test")
	if err != nil {
		t.Fatal(err)
	}

	return &scheduler.Scheduler{
		Repo:   &feed.Repo{DB: db, Clock: c, NewID: newID},
		Reader: reader,
		Clock:  c,
	}, c, prefs
}

func createFeed(t *testing.T, repo *feed.Repo, name string) feed.Feed {
	t.Helper()
	f, err := repo.Create(t.Context(), feed.Input{
		Name: name, Source: source.Source{Kind: source.KindRSSURL, Value: "https://example.com/" + name},
	})
	if err != nil {
		t.Fatal(err)
	}

	return f
}

func getFeed(t *testing.T, repo *feed.Repo, id string) feed.Feed {
	t.Helper()
	f, err := repo.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return f
}

func trackedItems(t *testing.T, repo *feed.Repo, id string) []feed.TrackedItem {
	t.Helper()
	items, err := repo.Items(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return items
}

func fetchDue(t *testing.T, s *scheduler.Scheduler) {
	t.Helper()
	if err := s.FetchDue(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func startFetchDue(t *testing.T, s *scheduler.Scheduler) <-chan error {
	t.Helper()
	var done sync.WaitGroup
	finished := make(chan error, 1)
	done.Go(func() { finished <- s.FetchDue(t.Context()) })
	t.Cleanup(done.Wait)

	return finished
}

func assertRead(t *testing.T, read <-chan source.Source, want source.Source) {
	t.Helper()
	if got := <-read; got != want {
		t.Fatalf("read source = %+v, want %+v", got, want)
	}
}
