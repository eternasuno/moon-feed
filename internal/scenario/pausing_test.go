package scenario

import (
	"net/http"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestPausingScripts_PausingAnIdleScriptStopsScheduledRuns(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	before := f.script(t, id)
	if before.Status != "active" || before.State != "idle" || before.NextRunAt == nil || before.LastRun == nil {
		t.Fatalf("script before pause = %+v, want active and idle with a scheduled run and history", before)
	}

	f.patchScript(t, id, catalog.ScriptPatch{Status: new("paused")})
	f.assertPausedIdle(t, id)
	f.clock.Advance(time.UnixMilli(*before.NextRunAt).Sub(f.clock.Now()))
	f.runDue(t)
	state := f.assertPausedIdle(t, id)
	if state.LastRun == nil || state.LastRun.ID != before.LastRun.ID {
		t.Fatalf("last run after polling at former due time = %+v, want run %s", state.LastRun, before.LastRun.ID)
	}
}

func TestPausingScripts_PausingDuringARunLetsItFinishWithoutSchedulingAnother(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	id := f.createScript(t, "P", feedTitle, feed.ID)
	blocked := f.transport.block(rssURL, oneRSS)
	f.startScheduler(t)
	<-blocked.entered
	<-f.clock.ready
	f.patchScript(t, id, catalog.ScriptPatch{Status: new("paused")})
	if state := f.script(t, id); state.Status != "paused" || state.State != "running" || state.NextRunAt != nil || state.LastRun != nil {
		t.Fatalf("script after pausing in flight = %+v, want paused and still running", state)
	}

	close(blocked.release)
	f.drainRuns(t)
	state := f.assertPausedIdle(t, id)
	if state.LastRun == nil || state.LastRun.Status != "succeeded" {
		t.Fatalf("run after pausing in flight = %+v, want succeeded", state.LastRun)
	}

	f.published(t, id, "RSS channel")
}

func TestPausingScripts_ResumingANeverRunScriptRunsItAtTheNextPoll(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.patchScript(t, id, catalog.ScriptPatch{Status: new("paused")})
	f.startScheduler(t)
	<-f.clock.ready
	f.drainRuns(t)
	if state := f.assertPausedIdle(t, id); state.LastRun != nil {
		t.Fatalf("last run before resume = %+v, want none", state.LastRun)
	}

	f.patchScript(t, id, catalog.ScriptPatch{Status: new("active")})
	pollAt := f.clock.Now().Add(pollInterval)
	f.clock.Advance(pollInterval)
	<-f.clock.ready
	f.drainRuns(t)
	state := f.script(t, id)
	if state.Status != "active" || state.LastRun == nil || state.LastRun.Status != "succeeded" || state.LastRun.StartedAt != pollAt.UnixMilli() {
		t.Fatalf("script after resuming and polling at %s = %+v, last run %+v", pollAt, state, state.LastRun)
	}

	f.published(t, id, "Empty")
}

func TestPausingScripts_ResumingAfterAFinishedRunRespectsTheInterval(t *testing.T) {
	for _, tc := range []struct {
		name        string
		resumeAfter time.Duration
		dueAfter    time.Duration
	}{
		{"resume at 10:30", 30 * time.Minute, time.Hour},
		{"resume at 11:30", 90 * time.Minute, 90 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.createScript(t, "P", emptyChannel)
			f.patchScript(t, id, catalog.ScriptPatch{IntervalMin: catalog.Some(60)})
			finished := f.clock.Now()
			f.runDue(t)
			f.patchScript(t, id, catalog.ScriptPatch{Status: new("paused")})
			state := f.assertPausedIdle(t, id)
			if state.LastRun == nil || state.LastRun.Status != "succeeded" || state.LastRun.FinishedAt != finished.UnixMilli() {
				t.Fatalf("last run = %+v, want successful run finished at %s", state.LastRun, finished)
			}

			f.clock.Advance(tc.resumeAfter)
			f.patchScript(t, id, catalog.ScriptPatch{Status: new("active")})
			state = f.script(t, id)
			due := finished.Add(tc.dueAfter)
			if state.Status != "active" || state.State != "idle" || state.NextRunAt == nil || *state.NextRunAt != due.UnixMilli() {
				t.Fatalf("resumed script = %+v, want active and idle, due at %s", state, due)
			}
		})
	}
}

func TestPausingScripts_TrialRunsStillWorkWhileAScriptIsPaused(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.patchScript(t, id, catalog.ScriptPatch{Status: new("paused")})
	f.assertPausedIdle(t, id)

	const draft = `return {title="Draft", link="https://example.com", description="Draft", items={}}`
	input := trialInput{ScriptID: id, Code: draft}
	result := decode[trialResult](t, f.request(t, http.MethodPost, "/api/trial", input, http.StatusOK))
	assertPreview(t, result, "Draft")
	if state := f.assertPausedIdle(t, id); state.LastRun != nil {
		t.Fatalf("last scheduled run after trial = %+v, want none", state.LastRun)
	}
}

func TestPausingScripts_ChangingTheIntervalOfAPausedScriptSchedulesNothing(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.patchScript(t, id, catalog.ScriptPatch{Status: new("paused")})
	f.assertPausedIdle(t, id)

	f.patchScript(t, id, catalog.ScriptPatch{IntervalMin: catalog.Some(30)})
	state := f.assertPausedIdle(t, id)
	if state.IntervalMin == nil || *state.IntervalMin != 30 {
		t.Fatalf("script after interval change = %+v, want interval of 30 minutes", state)
	}
}

func (f *fixture) assertPausedIdle(t *testing.T, id string) catalog.ScriptDetail {
	t.Helper()
	state := f.script(t, id)
	if state.Status != "paused" || state.State != "idle" || state.NextRunAt != nil {
		t.Fatalf("script = %+v, want paused and idle with no next run time", state)
	}

	return state
}
