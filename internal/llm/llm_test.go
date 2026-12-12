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
	if err := svc.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	if edit == nil {
		return db, svc
	}

	// Persist edits directly so tests can model stored settings that saving would reject.
	edit(&cfg)
	persistSettings(t, db, cfg)
	svc, err = settings.Load(t.Context(), db, ids.Sequence(), "test")
	if err != nil {
		t.Fatal(err)
	}

	return db, svc
}

func persistSettings(t *testing.T, db *store.DB, v settings.Settings) {
	t.Helper()
	encoded, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	var values map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &values); err != nil {
		t.Fatal(err)
	}

	for key, value := range values {
		if _, err := db.Write.ExecContext(t.Context(), `UPDATE settings SET value = ? WHERE key = ?`, string(value), key); err != nil {
			t.Fatal(err)
		}
	}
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
			"model":    "default-model",
			"messages": []any{map[string]any{"role": "user", "content": "hi"}},
		}},
		{"options", model.LLMRequest{Prompt: "hi", System: "sys", JSON: true}, map[string]any{
			"model": "default-model", "response_format": map[string]any{"type": "json_object"},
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
			reply, usage, err := client.Chat(t.Context(), tc.req)
			if err != nil || reply != "hello" || usage.Model != tc.want["model"] {
				t.Fatalf("Chat() = %q, %+v, %v", reply, usage, err)
			}

			assertTokenCounts(t, usage, 12, 30)

			if seen.URL.String() != "https://llm.example/v1/chat/completions" || seen.Header.Get("Authorization") != "Bearer key-1" {
				t.Errorf("request = %s auth %q", seen.URL, seen.Header.Get("Authorization"))
			}

			if !reflect.DeepEqual(body, tc.want) {
				t.Errorf("body = %v, want %v", body, tc.want)
			}
		})
	}
}

func TestChatUsagePresence(t *testing.T) {
	_, svc := newSettings(t, nil)
	for _, tc := range []struct {
		name   string
		usage  string
		counts bool
	}{
		{name: "absent"},
		{name: "null", usage: `,"usage":null`},
		{name: "zero counts", usage: `,"usage":{"prompt_tokens":0,"completion_tokens":0}`, counts: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"choices":[{"message":{"content":"hello"}}]` + tc.usage + `}`
			client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: respond(http.StatusOK, body)}}
			reply, usage, err := client.Chat(t.Context(), model.LLMRequest{Prompt: "hi"})
			if err != nil || reply != "hello" || usage.Model != "default-model" {
				t.Fatalf("Chat() = %q, %+v, %v", reply, usage, err)
			}

			if tc.counts {
				assertTokenCounts(t, usage, 0, 0)
			} else if usage.InputTokens != nil || usage.OutputTokens != nil {
				t.Fatalf("expected nil token counts, got %+v", usage)
			}
		})
	}
}

func TestChatFailures(t *testing.T) {
	cases := []struct {
		name      string
		edit      func(*settings.Settings)
		transport roundTripFunc
		want      string
		wantUsage model.LLMUsage
	}{
		{"no base URL", func(v *settings.Settings) { v.LLMBaseURL = "" }, nil, "llm not configured", model.LLMUsage{}},
		{"no key", func(v *settings.Settings) { v.LLMAPIKey = "" }, nil, "llm not configured", model.LLMUsage{}},
		{"no model", func(v *settings.Settings) { v.LLMModel = "" }, nil, "llm not configured", model.LLMUsage{}},
		{"blank model", func(v *settings.Settings) { v.LLMModel = "  " }, nil, "llm not configured", model.LLMUsage{}},
		{"HTTP error with message", nil, respond(http.StatusTooManyRequests, `{"error":{"message":"rate limited"}}`),
			"llm returned HTTP 429: rate limited", model.LLMUsage{Model: "default-model"}},
		{"HTTP error with usage", nil, respond(http.StatusBadRequest, `{"usage":{"prompt_tokens":7,"completion_tokens":3}}`),
			"llm returned HTTP 400", model.LLMUsage{Model: "default-model", InputTokens: new(int64(7)), OutputTokens: new(int64(3))}},
		{"HTTP error with malformed usage", nil, respond(http.StatusBadRequest, `{"error":{"message":"bad request"},"usage":{"prompt_tokens":"bad","completion_tokens":3}}`),
			"llm returned HTTP 400: bad request", model.LLMUsage{Model: "default-model"}},
		{"HTTP error without body", nil, respond(http.StatusBadGateway, `<html>`),
			"llm returned HTTP 502", model.LLMUsage{Model: "default-model"}},
		{"invalid body", nil, respond(http.StatusOK, `nope`),
			"llm returned an invalid response", model.LLMUsage{Model: "default-model"}},
		{"no choices", nil, respond(http.StatusOK, `{"choices":[],"usage":{"prompt_tokens":5,"completion_tokens":0}}`),
			"llm returned no choices", model.LLMUsage{Model: "default-model", InputTokens: new(int64(5)), OutputTokens: new(int64(0))}},
		{"transport", nil, func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}, "llm request failed: connection refused", model.LLMUsage{Model: "default-model"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, svc := newSettings(t, tc.edit)
			client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: tc.transport}}
			_, usage, err := client.Chat(t.Context(), model.LLMRequest{Prompt: "hi"})
			if err == nil || err.Error() != tc.want || !reflect.DeepEqual(usage, tc.wantUsage) {
				t.Fatalf("Chat() usage %+v, error %v; want %+v, %q", usage, err, tc.wantUsage, tc.want)
			}
		})
	}
}

func TestChatReportsUsageWithMalformedChoices(t *testing.T) {
	_, svc := newSettings(t, nil)
	body := `{"choices":[{"message":{"content":42}}],"usage":{"prompt_tokens":7,"completion_tokens":3}}`
	client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: respond(http.StatusOK, body)}}
	reply, usage, err := client.Chat(t.Context(), model.LLMRequest{Prompt: "hi"})
	if err == nil || err.Error() != "llm returned an invalid response" || reply != "" || usage.Model != "default-model" {
		t.Fatalf("Chat() = %q, %+v, %v", reply, usage, err)
	}

	assertTokenCounts(t, usage, 7, 3)
}

func TestChatRedactsRotatedKeyBeforeRecording(t *testing.T) {
	db, svc := newSettings(t, nil)
	const oldKey = "key-1"
	const want = "llm returned HTTP 429: rejected [redacted]"
	client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if got := req.Header.Get("Authorization"); got != "Bearer "+oldKey {
			t.Fatalf("unexpected Authorization header %q", got)
		}

		cfg := svc.Get()
		cfg.LLMAPIKey = "new-key"
		if err := svc.Save(t.Context(), cfg); err != nil {
			t.Fatal(err)
		}

		return respond(http.StatusTooManyRequests, `{"error":{"message":"rejected `+oldKey+`"}}`)(req)
	})}}
	_, usage, callErr := client.Chat(t.Context(), model.LLMRequest{Prompt: "hi"})
	if callErr == nil || callErr.Error() != want {
		t.Errorf("Chat() error = %v, want %q", callErr, want)
	}

	recorder := &llm.Usage{DB: db, Clock: clock.NewFake(time.Time{}), NewID: ids.Sequence(), Settings: svc}
	if err := recorder.Record(t.Context(), "", usage, callErr); err != nil {
		t.Fatal(err)
	}

	var recorded string
	if err := db.Read.QueryRowContext(t.Context(), `SELECT error FROM llm_calls WHERE status = 'failed'`).Scan(&recorded); err != nil || recorded != want {
		t.Fatalf("recorded error = %q, query error = %v, want %q", recorded, err, want)
	}
}

func assertTokenCounts(t *testing.T, usage model.LLMUsage, input, output int64) {
	t.Helper()
	if usage.InputTokens == nil || usage.OutputTokens == nil || *usage.InputTokens != input || *usage.OutputTokens != output {
		t.Fatalf("Chat() usage %+v, want %d input and %d output tokens", usage, input, output)
	}
}

type localClock struct {
	*clock.Fake
	location *time.Location
}

func (c localClock) Now() time.Time {
	return c.Fake.Now().In(c.location)
}

func TestUsageDailyQuota(t *testing.T) {
	db, svc := newSettings(t, func(v *settings.Settings) { v.LLMDailyTokenLimit = 100 })
	midnight := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	nonUTC := time.FixedZone("UTC-8", -8*60*60)
	now := localClock{Fake: clock.NewFake(midnight.Add(-time.Millisecond)), location: nonUTC}
	usage := &llm.Usage{DB: db, Clock: now, NewID: ids.Sequence(), Settings: svc}
	checkQuota(t, usage, 0, false)
	recordCall(t, usage, "", new(int64(1000)), nil, nil)
	now.Advance(time.Millisecond)
	checkQuota(t, usage, 0, false)
	recordCall(t, usage, "", new(int64(60)), nil, nil)
	recordCall(t, usage, "", nil, nil, nil)
	recordCall(t, usage, "", nil, new(int64(39)), nil)
	checkQuota(t, usage, 99, false)
	now.Advance(24*time.Hour - time.Millisecond)
	recordCall(t, usage, "", new(int64(1)), nil, errors.New("no choices"))
	checkQuota(t, usage, 100, true)
	now.Advance(time.Millisecond)
	recordCall(t, usage, "", new(int64(500)), nil, nil)
	checkQuota(t, usage, 500, true)

	// Re-check the prior UTC day after recording a call at the next midnight.
	usage.Clock = localClock{Fake: clock.NewFake(midnight.Add(time.Hour)), location: nonUTC}
	checkQuota(t, usage, 100, true)
	cfg := svc.Get()
	cfg.LLMDailyTokenLimit = 0
	if err := svc.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	checkQuota(t, usage, 100, false)
}

func TestUsageRecordsScriptAndFailure(t *testing.T) {
	db, svc := newSettings(t, func(v *settings.Settings) { v.BrowserlessToken = "browser-secret" })
	now := time.Date(2026, 12, 3, 0, 0, 0, 123_000_000, time.UTC)
	usage := &llm.Usage{DB: db, Clock: clock.NewFake(now), NewID: ids.Sequence(), Settings: svc}
	activeID, deletedID := usage.NewID(), usage.NewID()
	for _, id := range []string{activeID, deletedID} {
		_, err := db.Write.ExecContext(t.Context(), `INSERT INTO scripts (id, name, code, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, id, "script", "", "active", now.UnixMilli(), now.UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
	}

	if _, err := db.Write.ExecContext(t.Context(), `DELETE FROM scripts WHERE id = ?`, deletedID); err != nil {
		t.Fatal(err)
	}

	recordCall(t, usage, activeID, new(int64(4)), new(int64(6)), nil)
	var script, name, status, message string
	var input, output, calledAt int64
	err := db.Read.QueryRowContext(t.Context(), `SELECT script_id, model, status, error, input_tokens, output_tokens, called_at
		FROM llm_calls WHERE script_id = ?`, activeID).Scan(&script, &name, &status, &message, &input, &output, &calledAt)
	if err != nil || script != activeID || name != "test-model" || status != "succeeded" || message != "" || input != 4 || output != 6 || calledAt != now.UnixMilli() {
		t.Fatalf("recorded call = (%q, %q, %q, %q, %d, %d, %d), error %v", script, name, status, message, input, output, calledAt, err)
	}

	for _, id := range []string{"", usage.NewID(), deletedID} {
		recordCall(t, usage, id, nil, nil, errors.New("failed with key-1 and browser-secret"))
	}

	var count int
	err = db.Read.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM llm_calls WHERE script_id IS NULL
		AND model = ? AND status = ? AND error = ? AND input_tokens IS NULL AND output_tokens IS NULL`,
		"test-model", "failed", "failed with [redacted] and [redacted]").Scan(&count)
	if err != nil || count != 3 {
		t.Fatalf("matching failed calls = %d, %v; want 3", count, err)
	}
}

func TestUsagePrune(t *testing.T) {
	db, svc := newSettings(t, nil)
	cutoff := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	now := clock.NewFake(cutoff.Add(-time.Millisecond))
	usage := &llm.Usage{DB: db, Clock: now, NewID: ids.Sequence(), Settings: svc}
	for range 3 {
		recordCall(t, usage, "", nil, nil, nil)
		now.Advance(time.Millisecond)
	}

	usage.Clock = clock.NewFake(cutoff.Add(30 * 24 * time.Hour))
	if err := usage.Prune(t.Context()); err != nil {
		t.Fatal(err)
	}

	var count int
	var earliest, latest int64
	err := db.Read.QueryRowContext(t.Context(), `SELECT COUNT(*), MIN(called_at), MAX(called_at) FROM llm_calls`).Scan(&count, &earliest, &latest)
	if err != nil || count != 2 || earliest != cutoff.UnixMilli() || latest != cutoff.Add(time.Millisecond).UnixMilli() {
		t.Fatalf("retained calls: count %d, earliest %d, latest %d, error %v", count, earliest, latest, err)
	}
}

func checkQuota(t *testing.T, usage *llm.Usage, wantTokens int64, wantExceeded bool) {
	t.Helper()
	tokens, err := usage.Today(t.Context())
	exceeded, exceededErr := usage.Exceeded(t.Context())
	if err != nil || exceededErr != nil || tokens != wantTokens || exceeded != wantExceeded {
		t.Fatalf("Today() = %d, %v; Exceeded() = %t, %v; want %d, %t", tokens, err, exceeded, exceededErr, wantTokens, wantExceeded)
	}
}

func recordCall(t *testing.T, usage *llm.Usage, scriptID string, input, output *int64, callErr error) {
	t.Helper()
	data := model.LLMUsage{Model: "test-model", InputTokens: input, OutputTokens: output}
	if err := usage.Record(t.Context(), scriptID, data, callErr); err != nil {
		t.Fatal(err)
	}
}
