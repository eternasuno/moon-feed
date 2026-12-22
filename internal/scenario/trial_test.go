package scenario

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
)

type trialInput struct {
	ScriptID string   `json:"script_id,omitempty"`
	Code     string   `json:"code"`
	FeedIDs  []string `json:"feed_ids"`
}

type trialResult struct {
	OK    bool                    `json:"ok"`
	Error string                  `json:"error"`
	Logs  []string                `json:"logs"`
	XML   string                  `json:"xml"`
	Feed  *struct{ Title string } `json:"feed"`
}

func (f *fixture) trial(t *testing.T, input trialInput) trialResult {
	t.Helper()

	return decode[trialResult](t, f.request(t, http.MethodPost, "/api/trial", input, http.StatusOK))
}

// A trial can stay blocked at the upstream while test cleanup cancels its request.
func (f *fixture) startTrial(t *testing.T, input trialInput) <-chan *httptest.ResponseRecorder {
	t.Helper()
	req := f.sessionRequest(t, http.MethodPost, "/api/trial", input)
	ctx, cancel := context.WithCancel(req.Context())
	req = req.WithContext(ctx)
	result, done := make(chan *httptest.ResponseRecorder, 1), make(chan struct{})
	go func() {
		defer close(done)
		rec := httptest.NewRecorder()
		f.api.ServeHTTP(rec, req)
		result <- rec
	}()
	t.Cleanup(func() { cancel(); <-done })

	return result
}

func assertTrialPreview(t *testing.T, result <-chan *httptest.ResponseRecorder, title string) {
	t.Helper()
	rec := <-result
	if rec.Code != http.StatusOK {
		t.Fatalf("trial response = %d %s", rec.Code, rec.Body)
	}

	assertPreview(t, decode[trialResult](t, rec), title)
}

func assertPreview(t *testing.T, result trialResult, title string) {
	t.Helper()
	if !result.OK || result.Error != "" || result.Feed == nil || result.Feed.Title != title {
		t.Fatalf("trial result = %+v, want successful preview of %q", result, title)
	}

	if feed := parseRSS(t, result.XML); feed.Title != title {
		t.Fatalf("preview RSS title = %q, want %q", feed.Title, title)
	}

	if strings.Contains(result.XML, "<lastBuildDate>") {
		t.Fatalf("preview has a publication date: %s", result.XML)
	}
}

func TestTrialRun_TrialRunADraft(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	before := f.output(t, id, http.StatusOK).Body.String()
	beforeScript := f.script(t, id)
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	feed := f.createFeed(t, "Draft selection", atomURL, nil)
	input := trialInput{ScriptID: id, Code: `ctx.log("draft log"); ` + feedTitle, FeedIDs: []string{feed.ID}}
	result := f.trial(t, input)
	assertPreview(t, result, "Atom channel")
	if len(result.Logs) != 1 || result.Logs[0] != "draft log" || f.transport.count(atomURL) != 2 {
		t.Fatalf("trial logs or fetch count incorrect: %v, %d", result.Logs, f.transport.count(atomURL))
	}

	input.Code = `ctx.log("before invalid return"); return {link="", description="", items={}}`
	invalid := f.trial(t, input)
	assertContains(t, invalid.Error, "title: missing")
	if invalid.OK || invalid.Feed != nil || invalid.XML != "" || len(invalid.Logs) != 1 || invalid.Logs[0] != "before invalid return" {
		t.Fatalf("invalid trial result = %+v", invalid)
	}

	if after := f.script(t, id); !reflect.DeepEqual(after, beforeScript) {
		t.Fatalf("trial changed saved script: before %+v, after %+v", beforeScript, after)
	}

	if got := f.output(t, id, http.StatusOK).Body.String(); got != before {
		t.Fatal("trial changed published output")
	}
}

func TestTrialRun_TrialRunsReadTheCacheWithoutWriting(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", `ctx.cache("k", function() return 17 end); `+emptyChannel)
	f.runDue(t)
	f.assertCache(t, id, "k", "17")

	const code = `
assert(ctx.cache("k", function() error("k must be cached") end) == 17)
local function miss() ctx.log("computed m"); return 23 end
assert(ctx.cache("m", miss) == 23 and ctx.cache("m", miss) == 23)
` + emptyChannel
	for range 2 {
		result := f.trial(t, trialInput{ScriptID: id, Code: code, FeedIDs: []string{}})
		assertPreview(t, result, "Empty")
		if len(result.Logs) != 1 || result.Logs[0] != "computed m" {
			t.Fatalf("trial memoization logs = %v", result.Logs)
		}
	}

	f.assertCache(t, id, "k", "17")
	f.assertCache(t, id, "m", "")
}

func TestTrialRun_TrialAndRealRunsAreIndependent(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	saved := f.createFeed(t, "Saved", rssURL, nil)
	draft := f.createFeed(t, "Draft", atomURL, nil)
	id := f.createScript(t, "P", feedTitle, saved.ID)
	scheduled := f.transport.block(rssURL, oneRSS)
	preview := f.transport.block(atomURL, oneAtom)
	f.startSchedulerWithBlockedFetch(t, scheduled)
	draftCode := `local f = ctx.feeds()[1]; return {title="Draft " .. f.title, link=f.link, description=f.description, items={}}`
	result := f.startTrial(t, trialInput{ScriptID: id, Code: draftCode, FeedIDs: []string{draft.ID}})
	select {
	case <-preview.entered:
	case rec := <-result:
		t.Fatalf("trial returned before its live fetch: %d %s", rec.Code, rec.Body)
	}

	close(preview.release)
	assertTrialPreview(t, result, "Draft Atom channel")
	if state := f.script(t, id); state.State != "running" {
		t.Fatalf("trial changed real run state: %+v", state)
	}

	f.output(t, id, http.StatusNotFound)
	close(scheduled.release)
	f.drainRuns(t)
	f.published(t, id, "RSS channel")
}

func TestSchedulingRuns_GlobalConcurrency(t *testing.T) {
	t.Run("scheduled run defers to next poll", func(t *testing.T) { synctest.Test(t, scheduledRunDefersToNextPoll) })
	t.Run("trial run waits", func(t *testing.T) { synctest.Test(t, trialRunWaitsForSlot) })
}

func scheduledRunDefersToNextPoll(t *testing.T) {
	f := newFixture(t)
	prefs := f.prefs.Get()
	prefs.DefaultTimeoutSec = 3600
	f.request(t, http.MethodPut, "/api/settings", prefs, http.StatusOK)
	const queuedURL = "https://upstream.test/queued"
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	f.transport.set(queuedURL, upstreamResponse{body: oneRSS})
	realFeed := f.createFeed(t, "Scheduled", rssURL, nil)
	trialFeed := f.createFeed(t, "Trial", atomURL, nil)
	queuedFeed := f.createFeed(t, "Queued", queuedURL, nil)
	id := f.createScript(t, "Running", feedTitle, realFeed.ID)
	scheduled := f.transport.block(rssURL, oneRSS)
	trial := f.transport.block(atomURL, oneAtom)
	queued := f.transport.block(queuedURL, oneRSS)
	run := f.startSchedulerWithBlockedFetch(t, scheduled)
	result := f.startTrial(t, trialInput{Code: feedTitle, FeedIDs: []string{trialFeed.ID}})
	run.wait(t, trial.entered)
	queuedID := f.createScript(t, "Waiting", feedTitle, queuedFeed.ID)
	f.checkFullPoll(t, queuedID, trial, result)
	f.clock.Advance(pollInterval)
	run.wait(t, queued.entered)
	run.wait(t, f.clock.ready)
	if state := f.script(t, id); state.State != "running" {
		t.Fatalf("queued run should start while the first run is still active: %+v", state)
	}

	close(scheduled.release)
	close(queued.release)
	f.drainRuns(t)
	f.published(t, id, "RSS channel")
	f.published(t, queuedID, "RSS channel")
}

func (f *fixture) checkFullPoll(t *testing.T, queuedID string, trial *fetchBarrier, result <-chan *httptest.ResponseRecorder) {
	t.Helper()
	due := f.clock.Now()
	f.clock.Advance(pollInterval)
	synctest.Wait()
	select {
	case <-f.clock.ready:
	default:
		t.Fatal("scheduler blocked on the full gate")
	}

	f.assertDueAt(t, queuedID, due)

	if state := f.script(t, queuedID); state.State != "idle" || state.LastRun != nil {
		t.Fatalf("queued script started before a slot was released: %+v", state)
	}

	close(trial.release)
	assertTrialPreview(t, result, "Atom channel")
	synctest.Wait()
	f.assertDueAt(t, queuedID, due)
}

func trialRunWaitsForSlot(t *testing.T) {
	f := newFixture(t)
	const previewURL = "https://upstream.test/preview"
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	f.transport.set(previewURL, upstreamResponse{body: oneRSS})
	first := f.createFeed(t, "First", rssURL, nil)
	second := f.createFeed(t, "Second", atomURL, nil)
	preview := f.createFeed(t, "Preview", previewURL, nil)
	p := f.createScript(t, "P", feedTitle, first.ID)
	q := f.createScript(t, "Q", feedTitle, second.ID)
	pFetch := f.transport.block(rssURL, oneRSS)
	qFetch := f.transport.block(atomURL, oneAtom)
	trialFetch := f.transport.block(previewURL, oneRSS)
	run := f.startScheduler(t)
	run.wait(t, pFetch.entered)
	run.wait(t, qFetch.entered)
	run.wait(t, f.clock.ready)
	result := f.startTrial(t, trialInput{Code: feedTitle, FeedIDs: []string{preview.ID}})
	synctest.Wait()
	select {
	case <-trialFetch.entered:
		t.Fatal("trial fetched while both slots were occupied")
	case rec := <-result:
		t.Fatalf("trial returned before a slot was released: %d %s", rec.Code, rec.Body)
	default:
	}

	close(pFetch.release)
	run.wait(t, trialFetch.entered)
	f.published(t, p, "RSS channel")
	if state := f.script(t, q); state.State != "running" {
		t.Fatalf("trial should start while Q is still active: %+v", state)
	}

	close(trialFetch.release)
	assertTrialPreview(t, result, "RSS channel")
	close(qFetch.release)
	f.drainRuns(t)
	f.published(t, q, "Atom channel")
}
