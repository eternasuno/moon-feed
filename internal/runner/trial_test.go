package runner_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/llm"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func counts(t *testing.T, r *runner.Runner) [5]int {
	t.Helper()
	var count [5]int
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM scripts), (SELECT count(*) FROM outputs),
		(SELECT count(*) FROM cache_entries), (SELECT count(*) FROM jobs), (SELECT count(*) FROM runs)`).Scan(&count[0], &count[1], &count[2], &count[3], &count[4])
	if err != nil {
		t.Fatal(err)
	}

	return count
}

func TestTrialPreviewsDraftWithoutChangingStoredState(t *testing.T) {
	r, _, claim := fixture(t)
	run(t, r, claim)
	previous := output(t, r, claim.ScriptID)
	seedCache(t, r, claim.ScriptID, "cached")
	before := counts(t, r)
	var lastRunID string
	cacheQuery := `SELECT last_run_id FROM cache_entries WHERE script_id = ? AND key = ?`
	if err := r.DB.Read.QueryRowContext(t.Context(), cacheQuery, claim.ScriptID, "cached").Scan(&lastRunID); err != nil {
		t.Fatal(err)
	}

	res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, Code: `
		local a = ctx.cache("cached", function() error("expected stored value") end)
		local expected = "draft" .. string.rep("x", 1024 * 1024)
		local b = ctx.cache("memo", function() return expected end)
		local c = ctx.cache("memo", function() error("expected memo") end)
		assert(b == expected and c == expected)
		ctx.log(a, b:sub(1, 5), c:sub(1, 5))
		return {title=c:sub(1, 5), link="", description="", items={}}`})
	if err != nil || !res.OK || res.Feed == nil || res.Feed.Title != "draft" || !strings.Contains(res.XML, "<title>draft</title>") {
		t.Fatalf("trial result = %+v, error = %v", res, err)
	}

	if len(res.Logs) != 1 || res.Logs[0] != "stored draft draft" {
		t.Fatalf("trial logs = %v", res.Logs)
	}

	var mark string
	if err := r.DB.Read.QueryRowContext(t.Context(), cacheQuery, claim.ScriptID, "cached").Scan(&mark); err != nil {
		t.Fatal(err)
	}

	if after := counts(t, r); after != before || mark != lastRunID || output(t, r, claim.ScriptID) != previous {
		t.Fatalf("trial changed stored state: before=%v, after=%v, mark=%q", before, after, mark)
	}
}

type webFunc func(context.Context, model.FetchRequest) (model.FetchResponse, error)

func (f webFunc) Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error) {
	return f(ctx, req)
}

func (webFunc) Unblock(context.Context, model.UnblockRequest) (string, error) {
	return "", errors.New("unexpected unblock")
}

func TestTrialFetchesPagesAndRedactsSecrets(t *testing.T) {
	r, _, claim := fixture(t)
	cfg := r.Settings.Get()
	cfg.BrowserlessToken = "tok-secret"
	if err := r.Settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	useFetchers(r, nil, webFunc(func(_ context.Context, req model.FetchRequest) (model.FetchResponse, error) {
		return model.FetchResponse{Status: 200, URL: req.URL, Body: "page body"}, nil
	}))
	res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, Code: `
		local page = ctx.fetch("https://example.test/page")
		ctx.log(page.body, "tok-secret")
		error("failed with tok-secret", 0)`})
	if err != nil {
		t.Fatal(err)
	}

	if res.OK || res.Error != "failed with [redacted]" || len(res.Logs) != 1 || res.Logs[0] != "page body [redacted]" {
		t.Fatalf("trial result = %+v", res)
	}
}

type chatFunc func(context.Context, model.LLMRequest) (string, model.LLMUsage, error)

func (f chatFunc) Chat(ctx context.Context, req model.LLMRequest) (string, model.LLMUsage, error) {
	return f(ctx, req)
}

func TestTrialEnforcesAndRecordsDailyTokens(t *testing.T) {
	r, _, claim := fixture(t)
	cfg := r.Settings.Get()
	cfg.LLMDailyTokenLimit = 45
	if err := r.Settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	usage := &llm.Usage{DB: r.DB, Clock: r.Clock, NewID: r.NewID, Settings: r.Settings}
	r.LLMCalls = usage
	r.LLM = chatFunc(func(_ context.Context, req model.LLMRequest) (string, model.LLMUsage, error) {
		if req.Prompt == "broken" {
			return "", model.LLMUsage{Model: "test", InputTokens: new(int64(5))}, errors.New("llm returned no choices")
		}

		return "reply", model.LLMUsage{Model: "test", OutputTokens: new(int64(20))}, nil
	})
	res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, Code: `
		for _, prompt in ipairs({"a", "broken", "b", "c"}) do ctx.log(ctx.llm(prompt)) end
		return {title="t", link="", description="", items={}}`})
	if err != nil || !res.OK {
		t.Fatalf("trial = %+v, error = %v", res, err)
	}

	want := []string{"reply", "nil llm returned no choices", "reply", "nil daily token limit exceeded"}
	if !reflect.DeepEqual(res.Logs, want) {
		t.Errorf("logs = %q, want %q", res.Logs, want)
	}

	if tokens, err := usage.Today(t.Context()); err != nil || tokens != 45 {
		t.Errorf("recorded tokens = %d, %v; want 45", tokens, err)
	}
}

func TestTrialRendersDescriptionThatShrinksDuringSanitization(t *testing.T) {
	r, _, claim := fixture(t)
	res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, Code: `
		local description = "Kept<script>" .. string.rep("<", 200000) .. "</script>"
		return {title="Feed", link="", description=description, items={}}`})
	if err != nil || !res.OK {
		t.Fatalf("trial failed: %+v, error = %v", res.Error, err)
	}

	if !strings.Contains(res.XML, "<description>Kept</description>") || strings.Contains(res.XML, "script>") {
		t.Fatal("expected the RSS description to contain only the sanitized text")
	}
}

func TestTrialAndRealRunAreIndependent(t *testing.T) {
	r, _, claim := fixture(t)
	feedID := r.NewID()
	if _, err := r.DB.Write.ExecContext(t.Context(), `INSERT INTO feeds
		(id, name, url, max_items, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, feedID, "feed", "https://example.test/feed", nil, 0, 0); err != nil {
		t.Fatal(err)
	}

	realEntered, release := make(chan struct{}), make(chan struct{})
	useFetchers(r, fetchFunc(func(ctx context.Context, feed model.Feed) (model.FeedData, error) {
		if feed.ID != feedID {
			close(realEntered)
			select {
			case <-release:
			case <-ctx.Done():
				return model.FeedData{}, ctx.Err()
			}
		}

		if feed.ID == feedID && feed.MaxItems != r.Settings.Get().DefaultMaxItems {
			return model.FeedData{}, errors.New("trial feed did not use the default item limit")
		}

		return model.FeedData{ID: feed.ID, URL: feed.URL}, nil
	}), nil)
	claim.Feeds = []model.Feed{{ID: "real-snapshot"}}
	claim.Code = `ctx.feeds(); ` + valid
	if err := r.Gate.Acquire(t.Context()); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		defer r.Gate.Release()
		done <- r.Run(t.Context(), claim)
	}()
	<-realEntered
	res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, FeedIDs: []string{feedID},
		Code: `local feed = ctx.feeds()[1]; return {title=feed.id, link=feed.url, description="", items={}}`})
	close(release)
	if runErr := <-done; runErr != nil {
		t.Fatal(runErr)
	}

	if err != nil || !res.OK || res.Feed == nil || res.Feed.Title != feedID || res.Feed.Link != "https://example.test/feed" {
		t.Fatalf("trial result = %+v, error = %v", res, err)
	}

	if got := output(t, r, claim.ScriptID); !strings.Contains(got, "<title>result</title>") {
		t.Fatalf("real result = %s", got)
	}
}

func TestTrialUnknownFeed(t *testing.T) {
	r, _, _ := fixture(t)
	_, err := r.Trial(t.Context(), runner.TrialRequest{Code: valid, FeedIDs: []string{"missing"}})
	var validation *apperr.Error
	if !errors.As(err, &validation) || validation.Code != apperr.CodeValidation || validation.Field != "feed_ids" {
		t.Fatalf("expected feed validation error, got %v", err)
	}
}

func TestTrialValidatesLimitOverrides(t *testing.T) {
	r, _, _ := fixture(t)
	r.Gate = runner.NewGate(1)
	if err := r.Gate.Acquire(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer r.Gate.Release()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		field           string
		timeout, memory *int
	}{
		{"timeout_sec", new(settings.MinTimeoutSec - 1), nil},
		{"timeout_sec", new(settings.MaxTimeoutSec + 1), nil},
		{"memory_mib", nil, new(settings.MinMemoryMiB - 1)},
		{"memory_mib", nil, new(settings.MaxMemoryMiB + 1)},
	} {
		_, err := r.Trial(ctx, runner.TrialRequest{Code: valid, TimeoutSec: tc.timeout, MemoryMiB: tc.memory})
		var validation *apperr.Error
		if !errors.As(err, &validation) || validation.Code != apperr.CodeValidation || validation.Field != tc.field {
			t.Errorf("expected %s validation error, got %v", tc.field, err)
		}
	}
}

const allocateTrialMemory = `local large = string.rep("x", 20 * 1024 * 1024); ctx.log(#large); `

type gateWaitContext struct {
	context.Context
	waiting chan struct{}
}

func (ctx gateWaitContext) Done() <-chan struct{} {
	select {
	case ctx.waiting <- struct{}{}:
	default:
	}

	return ctx.Context.Done()
}

type trialClock struct {
	*clock.Fake
	timers chan time.Duration
}

func (c trialClock) After(d time.Duration) <-chan time.Time {
	timer := c.Fake.After(d)
	c.timers <- d

	return timer
}

func TestTrialUsesDefaultsAfterWaitingForGate(t *testing.T) {
	r, fake, _ := fixture(t)
	r.Gate = runner.NewGate(1)
	feedID := r.NewID()
	if _, err := r.DB.Write.ExecContext(t.Context(), `INSERT INTO feeds
		(id, name, url, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, feedID, "feed", "https://example.test/feed", 0, 0); err != nil {
		t.Fatal(err)
	}

	timers := make(chan time.Duration, 1)
	r.Clock = trialClock{Fake: fake, timers: timers}
	fetched := make(chan model.Feed, 1)
	useFetchers(r, fetchFunc(func(_ context.Context, feed model.Feed) (model.FeedData, error) {
		fetched <- feed

		return model.FeedData{}, nil
	}), nil)
	if err := r.Gate.Acquire(t.Context()); err != nil {
		t.Fatal(err)
	}

	ctx := gateWaitContext{Context: t.Context(), waiting: make(chan struct{}, 1)}
	var result runner.TrialResult
	done := make(chan error, 1)
	go func() {
		var err error
		result, err = r.Trial(ctx, runner.TrialRequest{FeedIDs: []string{feedID}, Code: `ctx.feeds(); ` + allocateTrialMemory + valid})
		done <- err
	}()
	<-ctx.waiting
	cfg := r.Settings.Get()
	cfg.DefaultTimeoutSec, cfg.DefaultMemoryMiB, cfg.DefaultMaxItems = 90, 16, 7
	saveErr := r.Settings.Save(t.Context(), cfg)
	r.Gate.Release()
	if err := <-done; err != nil || saveErr != nil {
		t.Fatalf("trial error = %v, settings save error = %v", err, saveErr)
	}

	select {
	case got := <-timers:
		if got != 90*time.Second {
			t.Errorf("trial timer = %v, want 90s", got)
		}
	default:
		t.Error("trial did not start a timer")
	}

	select {
	case feed := <-fetched:
		if feed.ID != feedID || feed.MaxItems != 7 {
			t.Errorf("trial fetched %+v, want feed %q with 7 items", feed, feedID)
		}
	default:
		t.Error("trial did not fetch the selected feed")
	}

	if result.OK || !strings.Contains(result.Error, "memory limit exceeded") {
		t.Fatalf("trial = %+v, want memory limit failure", result)
	}
}

func TestTrialAppliesTimeoutOverride(t *testing.T) {
	r, fake, _ := fixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	useFetchers(r, nil, webFunc(func(ctx context.Context, _ model.FetchRequest) (model.FetchResponse, error) {
		close(entered)
		select {
		case <-ctx.Done():
			return model.FetchResponse{}, ctx.Err()
		case <-release:
			return model.FetchResponse{}, nil
		}
	}))
	var result runner.TrialResult
	done := make(chan error, 1)
	go func() {
		var err error
		result, err = r.Trial(t.Context(), runner.TrialRequest{
			Code: `ctx.fetch("https://example.test"); ` + valid, TimeoutSec: new(30),
		})
		done <- err
	}()
	<-entered
	fake.Advance(31 * time.Second)
	close(release)
	if err := <-done; err != nil || result.OK || result.Error != "run deadline exceeded" {
		t.Fatalf("trial = %+v, error = %v; want run deadline exceeded", result, err)
	}
}

func TestTrialAppliesMemoryOverride(t *testing.T) {
	r, _, _ := fixture(t)
	req := runner.TrialRequest{Code: allocateTrialMemory + valid}
	if result, err := r.Trial(t.Context(), req); err != nil || !result.OK {
		t.Fatalf("trial with default memory = %+v, error = %v", result, err)
	}

	req.MemoryMiB = new(16)
	if result, err := r.Trial(t.Context(), req); err != nil || result.OK || !strings.Contains(result.Error, "memory limit exceeded") {
		t.Fatalf("trial with 16 MiB = %+v, error = %v; want memory limit failure", result, err)
	}
}

func TestTrialRecordsOnlyDispatchedCalls(t *testing.T) {
	r, _, claim := fixture(t)
	r.LLMCalls = &llm.Usage{DB: r.DB, Clock: r.Clock, NewID: r.NewID, Settings: r.Settings}
	r.LLM = chatFunc(func(_ context.Context, req model.LLMRequest) (string, model.LLMUsage, error) {
		if req.Prompt == "skip" {
			return "", model.LLMUsage{}, errors.New("llm not configured")
		}

		return "", model.LLMUsage{Model: "test"}, errors.New("transport failed")
	})
	for _, scriptID := range []string{claim.ScriptID, ""} {
		res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: scriptID, Code: `ctx.llm("skip"); ctx.llm("dispatch"); ` + valid})
		if err != nil || !res.OK {
			t.Fatalf("trial = %+v, error = %v", res, err)
		}
	}

	var count, associated, unsaved int
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT count(*), count(CASE WHEN script_id = ? THEN 1 END), count(CASE WHEN script_id IS NULL THEN 1 END)
  FROM llm_calls WHERE model = 'test' AND status = 'failed' AND error = 'transport failed' AND input_tokens IS NULL AND output_tokens IS NULL`, claim.ScriptID).
		Scan(&count, &associated, &unsaved)
	if err != nil || count != 2 || associated != 1 || unsaved != 1 {
		t.Fatalf("logged calls: count=%d associated=%d unsaved=%d err=%v", count, associated, unsaved, err)
	}

	if err := r.DB.Read.QueryRowContext(t.Context(), `SELECT count(*) FROM llm_calls`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("total logged calls=%d err=%v", count, err)
	}
}
