package runner_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/llm"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/runner"
)

func counts(t *testing.T, r *runner.Runner) [3]int {
	t.Helper()
	var count [3]int
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM scripts), (SELECT count(*) FROM outputs),
		(SELECT count(*) FROM cache_entries)`).Scan(&count[0], &count[1], &count[2])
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
		local b = ctx.cache("memo", function() return "draft" end)
		local c = ctx.cache("memo", function() error("expected memo") end)
		ctx.log(a, b, c)
		return {title=c, link="", description="", items={}}`})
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

func TestTrialFetchesPagesAndRedactsSecrets(t *testing.T) {
	r, _, claim := fixture(t)
	cfg := r.Settings.Get()
	cfg.BrowserlessToken = "tok-secret"
	if err := r.Settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	r.Web = webFunc(func(_ context.Context, req model.FetchRequest) (model.FetchResponse, error) {
		return model.FetchResponse{Status: 200, URL: req.URL, Body: "page body"}, nil
	})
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

type chatFunc func(context.Context, model.LLMRequest) (string, int64, error)

func (f chatFunc) Chat(ctx context.Context, req model.LLMRequest) (string, int64, error) {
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
	r.Usage = usage
	r.LLM = chatFunc(func(_ context.Context, req model.LLMRequest) (string, int64, error) {
		if req.Prompt == "broken" {
			return "", 5, errors.New("llm returned no choices")
		}

		return "reply", 20, nil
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
	cfg := r.Settings.Get()
	cfg.MaxOutputBytes = 1 << 20
	if err := r.Settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, Code: `
		local description = "Kept<script>" .. string.rep("<", 200000) .. "</script>"
		return {title="Feed", link="", description=description, items={}}`})
	if err != nil || !res.OK {
		t.Fatalf("trial failed: %+v, error = %v", res.Error, err)
	}

	if len(res.XML) > cfg.MaxOutputBytes || !strings.Contains(res.XML, "<description>Kept</description>") {
		t.Fatalf("expected a sanitized description within the output limit, got %d bytes", len(res.XML))
	}
}

func TestTrialAndRealRunAreIndependent(t *testing.T) {
	r, _, claim := fixture(t)
	subID := r.NewID()
	if _, err := r.DB.Write.ExecContext(t.Context(), `INSERT INTO subscriptions
		(id, name, url, max_items, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, subID, "feed", "https://example.test/feed", 2, 0, 0); err != nil {
		t.Fatal(err)
	}

	realEntered, release := make(chan struct{}), make(chan struct{})
	r.Fetcher = fetchFunc(func(ctx context.Context, sub model.Subscription) (model.Feed, error) {
		if sub.ID != subID {
			close(realEntered)
			select {
			case <-release:
			case <-ctx.Done():
				return model.Feed{}, ctx.Err()
			}
		}

		return model.Feed{ID: sub.ID, URL: sub.URL}, nil
	})
	claim.Subscriptions = []model.Subscription{{ID: "real-snapshot"}}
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
	res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, SubscriptionIDs: []string{subID},
		Code: `local feed = ctx.feeds()[1]; return {title=feed.id, link=feed.url, description="", items={}}`})
	close(release)
	if runErr := <-done; runErr != nil {
		t.Fatal(runErr)
	}

	if err != nil || !res.OK || res.Feed == nil || res.Feed.Title != subID || res.Feed.Link != "https://example.test/feed" {
		t.Fatalf("trial result = %+v, error = %v", res, err)
	}

	if got := output(t, r, claim.ScriptID); !strings.Contains(got, "<title>result</title>") {
		t.Fatalf("real result = %s", got)
	}
}

func TestTrialUnknownSubscription(t *testing.T) {
	r, _, _ := fixture(t)
	_, err := r.Trial(t.Context(), runner.TrialRequest{Code: valid, SubscriptionIDs: []string{"missing"}})
	var validation *apperr.Error
	if !errors.As(err, &validation) || validation.Code != apperr.CodeValidation || validation.Field != "subscription_ids" {
		t.Fatalf("expected subscription validation error, got %v", err)
	}
}
