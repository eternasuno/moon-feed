package scenario

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func (f *fixture) runNow(t *testing.T, id string, status int) {
	t.Helper()
	f.request(t, http.MethodPost, scriptsPath+"/"+id+"/run", nil, status)
}

func (f *fixture) runHistory(t *testing.T, id string) []catalog.RunSummary {
	t.Helper()
	rec := f.request(t, http.MethodGet, scriptsPath+"/"+id+"/runs", nil, http.StatusOK)

	return decode[[]catalog.RunSummary](t, rec)
}

func TestRunningAScriptNow_RunAnActiveIdleScriptNow(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	const code = `ctx.cache("k", function() return 17 end); ` + feedTitle
	id := f.createScript(t, "P", code, feed.ID)
	f.runDue(t)
	f.assertDueAt(t, id, f.clock.Now().Add(time.Hour))
	output := f.output(t, id, http.StatusOK).Body.String()
	history := f.runHistory(t, id)
	f.clock.Advance(20 * time.Minute)
	schedule := f.startScheduler(t)
	schedule.wait(t, f.clock.ready)
	blocked := f.transport.block(rssURL, oneRSS)
	f.runNow(t, id, http.StatusNoContent)
	f.assertDueAt(t, id, f.clock.Now())
	f.assertCache(t, id, "k", "17")
	if f.script(t, id).Code != code || f.output(t, id, http.StatusOK).Body.String() != output ||
		len(history) != 1 || !reflect.DeepEqual(f.runHistory(t, id), history) {
		t.Fatal("run-now request changed code, output or run history before the poll")
	}

	f.clock.Advance(pollInterval)
	schedule.wait(t, f.clock.ready)
	schedule.wait(t, blocked.entered)
	started := f.clock.Now()
	f.clock.Advance(time.Minute)
	close(blocked.release)
	f.drainRuns(t)
	last := f.script(t, id).LastRun
	if last == nil || last.Status != "succeeded" || last.StartedAt != started.UnixMilli() || last.FinishedAt != f.clock.Now().UnixMilli() {
		t.Fatalf("last run = %+v, want success from 10:25 to 10:26", last)
	}

	f.assertDueAt(t, id, f.clock.Now().Add(time.Hour))
}

func TestRunningAScriptNow_RunningAnAlreadyDueScriptNowKeepsItsDueTime(t *testing.T) {
	f := newFixture(t)
	f.clock.Advance(10 * time.Minute)
	id := f.createScript(t, "P", emptyChannel)
	due := f.clock.Now()
	f.clock.Advance(10 * time.Minute)
	f.runNow(t, id, http.StatusNoContent)
	f.assertDueAt(t, id, due)
}

func TestRunningAScriptNow_ARunningScriptCannotBeRunNow(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	id := f.createScript(t, "P", feedTitle, feed.ID)
	blocked := f.transport.block(rssURL, oneRSS)
	schedule := f.startSchedulerWithBlockedFetch(t, blocked)
	before := f.script(t, id)
	f.clock.Advance(time.Minute)
	f.runNow(t, id, http.StatusConflict)
	if after := f.script(t, id); after.State != "running" || !reflect.DeepEqual(after, before) {
		t.Fatalf("running script changed after conflict: %+v", after)
	}

	close(blocked.release)
	f.drainRuns(t)
	f.published(t, id, "RSS channel")
	due := f.clock.Now().Add(time.Hour)
	f.assertDueAt(t, id, due)
	f.clock.Advance(pollInterval)
	schedule.wait(t, f.clock.ready)
	f.drainRuns(t)
	if runs := f.runHistory(t, id); len(runs) != 1 {
		t.Fatalf("run history = %+v, want only the original run", runs)
	}

	f.assertDueAt(t, id, due)
}

func TestRunningAScriptNow_APausedScriptCannotBeRunNow(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.patchScript(t, id, catalog.ScriptPatch{Status: new("paused")})
	f.runNow(t, id, http.StatusConflict)
	if got := f.script(t, id); got.Status != "paused" || got.NextRunAt != nil {
		t.Fatalf("after conflict = %+v, want paused with no next run", got)
	}
}

func TestRunningAScriptNow_RunningAnUnknownScriptNow(t *testing.T) {
	f := newFixture(t)
	f.runNow(t, "unknown", http.StatusNotFound)
}

func TestRunningAScriptNow_RunningNowStillRespectsGlobalConcurrency(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	f.clock.Advance(time.Minute)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	feed := f.createFeed(t, "S", rssURL, nil)
	f.createScript(t, "Q", feedTitle, feed.ID)
	f.createScript(t, "R", feedTitle, feed.ID)
	blocked := f.transport.block(rssURL, oneRSS)
	schedule := f.startSchedulerWithBlockedFetch(t, blocked)
	schedule.wait(t, blocked.entered)
	due := f.clock.Now()
	f.runNow(t, id, http.StatusNoContent)
	f.clock.Advance(pollInterval)
	schedule.wait(t, f.clock.ready)
	f.assertDueAt(t, id, due)
	close(blocked.release)
	f.drainRuns(t)
	f.assertDueAt(t, id, due)
	f.clock.Advance(pollInterval)
	schedule.wait(t, f.clock.ready)
	f.drainRuns(t)
	if last := f.script(t, id).LastRun; last == nil || last.Status != "succeeded" || last.StartedAt != f.clock.Now().UnixMilli() {
		t.Fatalf("last run = %+v, want success on the first poll with capacity", last)
	}
}

func TestRunningAScriptNow_LaterChangesWinOverARunNowRequest(t *testing.T) {
	f := newFixture(t)
	paused := f.createScript(t, "Pause", emptyChannel)
	edited := f.createScript(t, "Interval", emptyChannel)
	f.runDue(t)
	finished := f.clock.Now()
	f.clock.Advance(20 * time.Minute)
	for _, id := range []string{paused, edited} {
		f.runNow(t, id, http.StatusNoContent)
		f.assertDueAt(t, id, f.clock.Now())
	}

	f.patchScript(t, paused, catalog.ScriptPatch{Status: new("paused")})
	if got := f.script(t, paused); got.Status != "paused" || got.NextRunAt != nil {
		t.Fatalf("after pause = %+v, want paused with no next run", got)
	}

	f.patchScript(t, edited, catalog.ScriptPatch{IntervalMin: catalog.Some(30)})
	f.assertDueAt(t, edited, finished.Add(30*time.Minute))
}
