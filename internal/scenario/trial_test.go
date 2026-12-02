package scenario

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
)

type trialInput struct {
	ScriptID        string   `json:"script_id"`
	Code            string   `json:"code"`
	SubscriptionIDs []string `json:"subscription_ids"`
}

type trialResult struct {
	OK    bool                    `json:"ok"`
	Error string                  `json:"error"`
	Logs  []string                `json:"logs"`
	XML   string                  `json:"xml"`
	Feed  *struct{ Title string } `json:"feed"`
}

// A trial can stay blocked at the upstream while test cleanup cancels its request.
func (f *fixture) startTrial(t *testing.T, input trialInput) <-chan *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/trial", strings.NewReader(string(body)))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(f.session)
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

func assertPreview(t *testing.T, result trialResult, title string) {
	t.Helper()
	if !result.OK || result.Error != "" || result.Feed == nil || result.Feed.Title != title {
		t.Fatalf("trial result = %+v, want successful preview of %q", result, title)
	}

	if feed := parseRSS(t, result.XML); feed.Title != title {
		t.Fatalf("preview RSS title = %q, want %q", feed.Title, title)
	}
}

func TestTrialRun_TrialRunADraft(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	before := f.output(t, id, http.StatusOK).Body.String()
	beforeScript := f.script(t, id)
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	sub := f.subscribe(t, "Draft selection", atomURL, nil)
	input := trialInput{ScriptID: id, Code: `ctx.log("draft log"); ` + feedTitle, SubscriptionIDs: []string{sub.ID}}
	result := decode[trialResult](t, f.request(t, http.MethodPost, "/api/trial", input, http.StatusOK))
	assertPreview(t, result, "Atom channel")
	if len(result.Logs) != 1 || result.Logs[0] != "draft log" || f.transport.count(atomURL) != 2 {
		t.Fatalf("trial logs or fetch count incorrect: %v, %d", result.Logs, f.transport.count(atomURL))
	}

	input.Code = `ctx.log("before invalid return"); return {link="", description="", items={}}`
	invalid := decode[trialResult](t, f.request(t, http.MethodPost, "/api/trial", input, http.StatusOK))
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
	var markBefore, markAfter string
	const markQuery = `SELECT last_run_id FROM cache_entries WHERE script_id = ? AND key = 'k'`
	if err := f.db.Read.QueryRowContext(t.Context(), markQuery, id).Scan(&markBefore); err != nil {
		t.Fatal(err)
	}

	const code = `
assert(ctx.cache("k", function() error("k must be cached") end) == 17)
local function miss() ctx.log("computed m"); return 23 end
assert(ctx.cache("m", miss) == 23 and ctx.cache("m", miss) == 23)
` + emptyChannel
	for range 2 {
		result := decode[trialResult](t, f.request(t, http.MethodPost, "/api/trial", trialInput{ScriptID: id, Code: code}, http.StatusOK))
		assertPreview(t, result, "Empty")
		if len(result.Logs) != 1 || result.Logs[0] != "computed m" {
			t.Fatalf("trial memoization logs = %v", result.Logs)
		}
	}

	f.assertCache(t, id, "k", "17")
	f.assertCache(t, id, "m", "")
	if err := f.db.Read.QueryRowContext(t.Context(), markQuery, id).Scan(&markAfter); err != nil {
		t.Fatal(err)
	}

	if markAfter != markBefore {
		t.Fatalf("trial changed cache usage mark from %q to %q", markBefore, markAfter)
	}
}

func TestTrialRun_TrialAndRealRunsAreIndependent(t *testing.T) {
	f := newFixture(t)
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	saved := f.subscribe(t, "Saved", rssURL, nil)
	draft := f.subscribe(t, "Draft", atomURL, nil)
	id := f.createScript(t, "P", feedTitle, saved.ID)
	scheduled := f.transport.block(rssURL, oneRSS)
	preview := f.transport.block(atomURL, oneAtom)
	f.startScheduler(t)
	<-scheduled.entered
	<-f.clock.ready
	result := f.startTrial(t, trialInput{ScriptID: id, Code: feedTitle, SubscriptionIDs: []string{draft.ID}})
	select {
	case <-preview.entered:
	case rec := <-result:
		t.Fatalf("trial returned before its live fetch: %d %s", rec.Code, rec.Body)
	}

	close(preview.release)
	rec := <-result
	if rec.Code != http.StatusOK {
		t.Fatalf("trial response = %d %s", rec.Code, rec.Body)
	}

	assertPreview(t, decode[trialResult](t, rec), "Atom channel")
	if state := f.script(t, id); state.Status != "running" {
		t.Fatalf("trial changed real run state: %+v", state)
	}

	f.output(t, id, http.StatusNotFound)
	close(scheduled.release)
	f.drainRuns(t)
	f.published(t, id, "RSS channel")
}

func TestSchedulingRuns_GlobalConcurrency(t *testing.T) {
	t.Run("scheduled run waits", func(t *testing.T) { synctest.Test(t, scheduledRunWaitsForSlot) })
	t.Run("trial run waits", func(t *testing.T) { synctest.Test(t, trialRunWaitsForSlot) })
}

func scheduledRunWaitsForSlot(t *testing.T) {
	f := newFixture(t)
	const queuedURL = "https://upstream.test/queued"
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	f.transport.set(queuedURL, upstreamResponse{body: oneRSS})
	realSub := f.subscribe(t, "Scheduled", rssURL, nil)
	trialSub := f.subscribe(t, "Trial", atomURL, nil)
	queuedSub := f.subscribe(t, "Queued", queuedURL, nil)
	id := f.createScript(t, "Running", feedTitle, realSub.ID)
	scheduled := f.transport.block(rssURL, oneRSS)
	trial := f.transport.block(atomURL, oneAtom)
	queued := f.transport.block(queuedURL, oneRSS)
	f.startScheduler(t)
	<-scheduled.entered
	<-f.clock.ready
	result := f.startTrial(t, trialInput{Code: feedTitle, SubscriptionIDs: []string{trialSub.ID}})
	<-trial.entered
	queuedID := f.createScript(t, "Waiting", feedTitle, queuedSub.ID)
	f.clock.Advance(pollInterval)
	synctest.Wait()
	select {
	case <-queued.entered:
		t.Fatal("third run fetched while both slots were occupied")
	case <-f.clock.ready:
		t.Fatal("scheduler passed a due script while both slots were occupied")
	default:
	}

	if state := f.script(t, queuedID); state.Status != "never" {
		t.Fatalf("queued script started before a slot was released: %+v", state)
	}

	close(trial.release)
	<-queued.entered
	<-f.clock.ready
	rec := <-result
	if rec.Code != http.StatusOK {
		t.Fatalf("trial response = %d %s", rec.Code, rec.Body)
	}

	assertPreview(t, decode[trialResult](t, rec), "Atom channel")
	if state := f.script(t, id); state.Status != "running" {
		t.Fatalf("queued run should start while the first run is still active: %+v", state)
	}

	close(scheduled.release)
	close(queued.release)
	f.drainRuns(t)
	f.published(t, id, "RSS channel")
	f.published(t, queuedID, "RSS channel")
}

func trialRunWaitsForSlot(t *testing.T) {
	f := newFixture(t)
	const previewURL = "https://upstream.test/preview"
	f.transport.set(rssURL, upstreamResponse{body: oneRSS})
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	f.transport.set(previewURL, upstreamResponse{body: oneRSS})
	first := f.subscribe(t, "First", rssURL, nil)
	second := f.subscribe(t, "Second", atomURL, nil)
	preview := f.subscribe(t, "Preview", previewURL, nil)
	p := f.createScript(t, "P", feedTitle, first.ID)
	q := f.createScript(t, "Q", feedTitle, second.ID)
	pFetch := f.transport.block(rssURL, oneRSS)
	qFetch := f.transport.block(atomURL, oneAtom)
	trialFetch := f.transport.block(previewURL, oneRSS)
	f.startScheduler(t)
	<-pFetch.entered
	<-qFetch.entered
	<-f.clock.ready
	result := f.startTrial(t, trialInput{Code: feedTitle, SubscriptionIDs: []string{preview.ID}})
	synctest.Wait()
	select {
	case <-trialFetch.entered:
		t.Fatal("trial fetched while both slots were occupied")
	case rec := <-result:
		t.Fatalf("trial returned before a slot was released: %d %s", rec.Code, rec.Body)
	default:
	}

	close(pFetch.release)
	<-trialFetch.entered
	f.published(t, p, "RSS channel")
	if state := f.script(t, q); state.Status != "running" {
		t.Fatalf("trial should start while Q is still active: %+v", state)
	}

	close(trialFetch.release)
	rec := <-result
	if rec.Code != http.StatusOK {
		t.Fatalf("trial response = %d %s", rec.Code, rec.Body)
	}

	assertPreview(t, decode[trialResult](t, rec), "RSS channel")
	close(qFetch.release)
	f.drainRuns(t)
	f.published(t, q, "Atom channel")
}
