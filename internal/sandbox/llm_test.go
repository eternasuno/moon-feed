package sandbox_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func replying(reply string, err error, seen *[]model.LLMRequest) *fakeHost {
	return &fakeHost{llm: func(_ context.Context, req model.LLMRequest) (string, error) {
		if seen != nil {
			*seen = append(*seen, req)
		}

		return reply, err
	}}
}

func TestLLMMapsRequestAndText(t *testing.T) {
	var seen []model.LLMRequest
	code := `
		local a = ctx.llm("Summarize", {system = "Be brief", model = "m1", max_tokens = 50})
		local b = ctx.llm("Plain")
		return {a = a, b = b}`
	result := sandbox.Run(t.Context(), code, replying("short", nil, &seen), sandbox.DefaultLimits)
	if result.Err != nil || !reflect.DeepEqual(result.Value, map[string]any{"a": "short", "b": "short"}) {
		t.Fatalf("Run = %+v", result)
	}

	want := []model.LLMRequest{
		{Prompt: "Summarize", System: "Be brief", Model: "m1", MaxTokens: 50},
		{Prompt: "Plain"},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("requests = %+v, want %+v", seen, want)
	}
}

func TestLLMParsesJSONReplies(t *testing.T) {
	cases := map[string]any{
		`{"tags": ["a", "b"], "score": 2, "ratio": 0.5}`: map[string]any{
			"tags": []any{"a", "b"}, "score": int64(2), "ratio": 0.5,
		},
		"```json\n{\"ok\": true}\n```": map[string]any{"ok": true},
		"```\n[1, 2]\n```":             []any{int64(1), int64(2)},
	}
	for reply, want := range cases {
		t.Run(reply, func(t *testing.T) {
			var seen []model.LLMRequest
			code := `return {value = ctx.llm("Classify", {json = true})}`
			result := sandbox.Run(t.Context(), code, replying(reply, nil, &seen), sandbox.DefaultLimits)
			if result.Err != nil || !reflect.DeepEqual(result.Value, map[string]any{"value": want}) {
				t.Fatalf("Run = %+v, want %v", result, want)
			}

			if len(seen) != 1 || !seen[0].JSON {
				t.Errorf("requests = %+v, want one JSON request", seen)
			}
		})
	}
}

func TestLLMReturnsOrdinaryFailures(t *testing.T) {
	cases := []struct {
		name, reply string
		err         error
		want        string
	}{
		{"host failure", "", errors.New("daily token limit exceeded"), "daily token limit exceeded"},
		{"invalid JSON", "not json", nil, "invalid JSON reply"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code := `local v, err = ctx.llm("x", {json = true}) return {missing = v == nil, err = err}`
			result := sandbox.Run(t.Context(), code, replying(tc.reply, tc.err, nil), sandbox.DefaultLimits)
			value, _ := result.Value.(map[string]any)
			message, _ := value["err"].(string)
			if result.Err != nil || value["missing"] != true || len(message) < len(tc.want) || message[:len(tc.want)] != tc.want {
				t.Fatalf("Run = %+v, want err starting with %q", result, tc.want)
			}
		})
	}
}

func TestLLMRejectsInvalidArguments(t *testing.T) {
	host := &fakeHost{llm: func(context.Context, model.LLMRequest) (string, error) {
		t.Error("host called with invalid arguments")

		return "", nil
	}}
	cases := map[string]string{
		`ctx.llm()`:                         "bad argument",
		`ctx.llm(1)`:                        "prompt must be a string",
		`ctx.llm("p", true)`:                "options must be a table",
		`ctx.llm("p", {max_tokens = 0})`:    `invalid option "max_tokens"`,
		`ctx.llm("p", {max_tokens = 1.5})`:  `invalid option "max_tokens"`,
		`ctx.llm("p", {json = "yes"})`:      `invalid option "json"`,
		`ctx.llm("p", {temperature = 0.2})`: `unknown option "temperature"`,
	}
	for call, want := range cases {
		t.Run(call, func(t *testing.T) {
			assertError(t, sandbox.Run(t.Context(), call+" return {}", host, sandbox.DefaultLimits).Err, want)
		})
	}
}
