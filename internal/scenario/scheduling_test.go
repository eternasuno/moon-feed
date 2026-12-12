package scenario

import (
	"net/http"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/runner"
)

func TestSchedulingRuns_FirstRunRightAfterCreation(t *testing.T) {
	f := newFixture(t)
	run := f.startScheduler(t)
	run.wait(t, f.clock.ready)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	p := f.createScript(t, "Has selection", feedTitle, feed.ID)
	q := f.createScript(t, "No selection", emptyChannel)
	for _, id := range []string{p, q} {
		if state := f.script(t, id); state.Status != "active" || state.State != "idle" || state.LastRun != nil {
			t.Fatalf("script before next poll = %+v, want active and idle with no last run", state)
		}
	}

	f.clock.Advance(pollInterval)
	run.wait(t, f.clock.ready)
	f.drainRuns(t)
	f.published(t, p, "RSS channel")
	f.published(t, q, "Empty")
}

func TestSchedulingRuns_IntervalCountsFromTheEndOfThePreviousRun(t *testing.T) {
	f := newFixture(t)
	prefs := f.prefs.Get()
	prefs.DefaultTimeoutSec = 3600
	f.request(t, http.MethodPut, "/api/settings", prefs, http.StatusOK)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	id := f.createScript(t, "P", feedTitle, feed.ID)
	started := f.clock.Now()
	blocked := f.transport.block(rssURL, oneRSS)
	schedule := f.startSchedulerWithBlockedFetch(t, blocked)

	f.clock.Advance(55 * time.Minute)
	schedule.wait(t, f.clock.ready)
	if next := f.script(t, id).NextRunAt; next != nil {
		t.Fatalf("running script still has a scheduled run at %d", *next)
	}

	if count := f.transport.count(rssURL); count != 2 {
		t.Fatalf("validation plus one run should fetch twice, got %d", count)
	}

	// The production run deadline tops out at one hour. A 70-minute run
	// therefore fails, and its interval must still count from finalization.
	f.clock.Advance(15 * time.Minute)
	schedule.wait(t, f.clock.ready)
	close(blocked.release)
	f.drainRuns(t)
	run := f.assertFailure(t, id, "run deadline exceeded")
	finished := started.Add(70 * time.Minute)
	if run.StartedAt != started.UnixMilli() || run.FinishedAt != finished.UnixMilli() {
		t.Fatalf("run timestamps = %+v, want %s through %s", run, started, finished)
	}

	f.assertDueAt(t, id, started.Add(130*time.Minute))
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.clock.Advance(55 * time.Minute)
	schedule.wait(t, f.clock.ready)
	f.drainRuns(t)
	if got := f.transport.count(rssURL); got != 2 {
		t.Fatalf("script ran before 12:10, request count %d", got)
	}

	f.clock.Advance(5 * time.Minute)
	schedule.wait(t, f.clock.ready)
	f.drainRuns(t)
	f.published(t, id, "RSS channel")
}

func TestSchedulingRuns_ChangingTheInterval(t *testing.T) {
	t.Run("idle with future due time", func(t *testing.T) {
		f := newFixture(t)
		id := f.createScript(t, "P", emptyChannel)
		f.runDue(t)
		finished := f.clock.Now()
		f.clock.Advance(10 * time.Minute)
		f.patchScript(t, id, catalog.ScriptPatch{IntervalMin: catalog.Some(30)})
		f.assertDueAt(t, id, finished.Add(30*time.Minute))
		f.clock.Advance(15 * time.Minute)
		f.runDue(t)
		f.assertDueAt(t, id, finished.Add(30*time.Minute))
		f.clock.Advance(5 * time.Minute)
		f.runDue(t)
		f.assertDueAt(t, id, finished.Add(time.Hour))
	})
	t.Run("idle with overdue time", func(t *testing.T) {
		f := newFixture(t)
		id := f.createScript(t, "P", emptyChannel)
		f.runDue(t)
		f.clock.Advance(20 * time.Minute)
		f.patchScript(t, id, catalog.ScriptPatch{IntervalMin: catalog.Some(15)})
		f.runDue(t)
		f.assertDueAt(t, id, f.clock.Now().Add(15*time.Minute))
	})
	t.Run("while running", func(t *testing.T) {
		f := newFixture(t)
		f.transport.set(rssURL, upstreamResponse{body: oneRSS})
		feed := f.createFeed(t, "S", rssURL, nil)
		id := f.createScript(t, "P", feedTitle, feed.ID)
		blocked := f.transport.block(rssURL, oneRSS)
		f.startSchedulerWithBlockedFetch(t, blocked)
		f.patchScript(t, id, catalog.ScriptPatch{IntervalMin: catalog.Some(30)})
		f.clock.Advance(2 * time.Minute)
		close(blocked.release)
		f.drainRuns(t)
		f.published(t, id, "RSS channel")
		f.assertDueAt(t, id, f.clock.Now().Add(30*time.Minute))
	})
}

func TestSchedulingRuns_FollowingTheDefaultInterval(t *testing.T) {
	t.Run("default changes apply from the next finish", func(t *testing.T) {
		f := newFixture(t)
		id := f.createScript(t, "P", emptyChannel)
		f.runDue(t)
		finished := f.clock.Now()
		prefs := f.prefs.Get()
		prefs.DefaultIntervalMin = 120
		f.request(t, http.MethodPut, "/api/settings", prefs, http.StatusOK)
		f.assertDueAt(t, id, finished.Add(time.Hour))
		f.clock.Advance(time.Hour)
		f.runDue(t)
		f.assertDueAt(t, id, f.clock.Now().Add(2*time.Hour))
	})
	t.Run("switching back to the default", func(t *testing.T) {
		f := newFixture(t)
		id := f.createScript(t, "P", emptyChannel)
		f.patchScript(t, id, catalog.ScriptPatch{IntervalMin: catalog.Some(30)})
		f.runDue(t)
		finished := f.clock.Now()
		f.assertDueAt(t, id, finished.Add(30*time.Minute))
		f.patchScript(t, id, catalog.ScriptPatch{IntervalMin: catalog.Null[int]()})
		if state := f.script(t, id); state.IntervalMin != nil {
			t.Fatalf("interval = %d, want the global default", *state.IntervalMin)
		}

		f.assertDueAt(t, id, finished.Add(time.Hour))
	})
}

func TestSchedulingRuns_Restart(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	id := f.createScript(t, "P", feedTitle, feed.ID)
	blocked := f.transport.block(rssURL, oneRSS)
	schedule := f.startSchedulerWithBlockedFetch(t, blocked)
	schedule.stop()
	if state := f.script(t, id); state.State != "running" || state.LastRun != nil {
		t.Fatalf("shutdown did not leave an interrupted claim: %+v", state)
	}

	f.clock.Advance(20 * time.Minute)
	restarted := *f.scheduler
	runs := *restarted.Runner
	runs.Gate = runner.NewGate(f.prefs.Get().Concurrency)
	restarted.Runner = &runs
	if err := restarted.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}

	run := f.assertFailure(t, id, "interrupted by restart")
	if run.FinishedAt != f.clock.Now().UnixMilli() {
		t.Fatalf("recovered finish = %v, want %s", run.FinishedAt, f.clock.Now())
	}

	f.assertDueAt(t, id, f.clock.Now().Add(time.Hour))
	f.output(t, id, http.StatusNotFound)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.scheduler = &restarted
	f.runDue(t)
	f.assertFailure(t, id, "interrupted by restart")
	f.clock.Advance(time.Hour)
	f.runDue(t)
	f.published(t, id, "RSS channel")
}
