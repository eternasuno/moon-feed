package llm_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/llm"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func respond(status int, body string) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func newSettings(t *testing.T, edit func(*settings.Settings)) (*store.DB, *settings.Service) {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })
	svc, err := settings.Load(t.Context(), db, ids.Sequence(), "test")
	if err != nil {
		t.Fatal(err)
	}

	cfg := svc.Get()
	cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel = "https://llm.example/v1/", "key-1", "default-model"
	cfg.LLMDefaultMaxTokens, cfg.LLMMaxTokensCap = 100, 500
	if edit != nil {
		edit(&cfg)
	}

	if err := svc.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	return db, svc
}

const okReply = `{"choices":[{"message":{"role":"assistant","content":"hello"}}],
	"usage":{"prompt_tokens":12,"completion_tokens":30,"total_tokens":42}}`

func TestChatRequestShape(t *testing.T) {
	cases := []struct {
		name string
		req  model.LLMRequest
		want map[string]any
	}{
		{"defaults", model.LLMRequest{Prompt: "hi"}, map[string]any{
			"model": "default-model", "max_tokens": 100.0,
			"messages": []any{map[string]any{"role": "user", "content": "hi"}},
		}},
		{"options and cap", model.LLMRequest{Prompt: "hi", System: "sys", Model: "m2", MaxTokens: 9000, JSON: true}, map[string]any{
			"model": "m2", "max_tokens": 500.0, "response_format": map[string]any{"type": "json_object"},
			"messages": []any{
				map[string]any{"role": "system", "content": "sys"},
				map[string]any{"role": "user", "content": "hi"},
			},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]any
			var seen *http.Request
			_, svc := newSettings(t, nil)
			client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				seen = req
				_ = json.NewDecoder(req.Body).Decode(&body)

				return respond(http.StatusOK, okReply)(req)
			})}}
			reply, tokens, err := client.Chat(t.Context(), tc.req)
			if err != nil || reply != "hello" || tokens != 42 {
				t.Fatalf("Chat() = %q, %d, %v", reply, tokens, err)
			}

			if seen.URL.String() != "https://llm.example/v1/chat/completions" || seen.Header.Get("Authorization") != "Bearer key-1" {
				t.Errorf("request = %s auth %q", seen.URL, seen.Header.Get("Authorization"))
			}

			if !reflect.DeepEqual(body, tc.want) {
				t.Errorf("body = %v, want %v", body, tc.want)
			}
		})
	}
}

func TestChatFailures(t *testing.T) {
	cases := []struct {
		name       string
		edit       func(*settings.Settings)
		transport  roundTripFunc
		want       string
		wantTokens int64
	}{
		{"no base URL", func(v *settings.Settings) { v.LLMBaseURL = "" }, nil, "llm not configured", 0},
		{"no key", func(v *settings.Settings) { v.LLMAPIKey = "" }, nil, "llm not configured", 0},
		{"no model", func(v *settings.Settings) { v.LLMModel = "" }, nil, "llm not configured", 0},
		{"HTTP error with message", nil, respond(http.StatusTooManyRequests, `{"error":{"message":"rate limited"}}`), "llm returned HTTP 429: rate limited", 0},
		{"HTTP error without body", nil, respond(http.StatusBadGateway, `<html>`), "llm returned HTTP 502", 0},
		{"invalid body", nil, respond(http.StatusOK, `nope`), "llm returned an invalid response", 0},
		{"no choices", nil, respond(http.StatusOK, `{"choices":[],"usage":{"prompt_tokens":5,"completion_tokens":0}}`), "llm returned no choices", 5},
		{"transport", nil, func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}, "llm request failed: connection refused", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, svc := newSettings(t, tc.edit)
			client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: tc.transport}}
			_, tokens, err := client.Chat(t.Context(), model.LLMRequest{Prompt: "hi"})
			if err == nil || err.Error() != tc.want || tokens != tc.wantTokens {
				t.Fatalf("Chat() tokens %d, error %v; want %d, %q", tokens, err, tc.wantTokens, tc.want)
			}
		})
	}
}

func TestUsageDailyQuota(t *testing.T) {
	db, svc := newSettings(t, func(v *settings.Settings) { v.LLMDailyTokenLimit = 100 })
	now := clock.NewFake(time.Date(2026, 12, 3, 23, 59, 0, 0, time.UTC))
	usage := &llm.Usage{DB: db, Clock: now, NewID: ids.Sequence(), Settings: svc}
	check := func(wantTokens int64, wantExceeded bool) {
		t.Helper()
		tokens, err := usage.Today(t.Context())
		exceeded, exceededErr := usage.Exceeded(t.Context())
		if err != nil || exceededErr != nil || tokens != wantTokens || exceeded != wantExceeded {
			t.Fatalf("Today() = %d, %v; Exceeded() = %t, %v; want %d, %t", tokens, err, exceeded, exceededErr, wantTokens, wantExceeded)
		}
	}

	check(0, false)
	for _, tokens := range []int64{60, 0, 39} {
		if err := usage.Add(t.Context(), tokens); err != nil {
			t.Fatal(err)
		}
	}
	check(99, false)
	if err := usage.Add(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	check(100, true)

	now.Advance(time.Minute)
	check(0, false)

	cfg := svc.Get()
	cfg.LLMDailyTokenLimit = 0
	if err := svc.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := usage.Add(t.Context(), 1_000_000); err != nil {
		t.Fatal(err)
	}
	check(1_000_000, false)
}
