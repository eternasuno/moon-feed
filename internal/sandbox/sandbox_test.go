package sandbox_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

const keepItem = `function process(item, ctx) return item end`

func testItem() item.Item {
	return item.Item{
		Title: "Upstream", Link: "https://example.com/a", Description: "Summary",
		Content: "<script>raw</script>", Author: "Author", Categories: []string{"news", "tech"},
		PubDate: "2026-12-01T08:00:00Z",
	}
}

func TestRunReturnValues(t *testing.T) {
	input := testItem()
	runner := sandbox.Runner{Limits: sandbox.DefaultLimits}
	cases := []struct {
		name, values, message string
		status                item.Status
		output                item.Item
	}{
		{"unchanged", `item`, "", item.StatusProcessed, input},
		{"partial", `{title = "A"}`, "", item.StatusProcessed, item.Item{Title: "A", Categories: []string{}}},
		{"date", `{title = "A", pubDate = "2026-12-01T08:00:00Z"}`, "", item.StatusProcessed,
			item.Item{Title: "A", PubDate: "2026-12-01T08:00:00Z", Categories: []string{}}},
		{"first return", `nil, item`, "", item.StatusFiltered, input},
		{"non-table", `"skip"`, item.ErrNotItem.Error(), item.StatusFailed, input},
		{"unknown", `{title = "A", foo = 1}`, "unknown field: foo", item.StatusFailed, input},
		{"wrong type", `{title = 1}`, "wrong field type: title", item.StatusFailed, input},
		{"invalid date", `{title = "A", pubDate = "yesterday"}`, "invalid pubDate", item.StatusFailed, input},
		{"no title or description", `{link = "https://example.com/a"}`, "title and description both empty", item.StatusFailed, input},
		{"empty table", `{}`, "title and description both empty", item.StatusFailed, input},
		{"sequence root", `{"A"}`, item.ErrNotItem.Error(), item.StatusFailed, input},
		{"sparse sequence", `{title = "A", categories = {[1] = "a", [3] = "b"}}`, "wrong field type: categories", item.StatusFailed, input},
		{"non-string key", `{title = "A", [2] = true}`, "unknown field: [2]", item.StatusFailed, input},
		{"function field", `{title = function() end}`, "wrong field type: title", item.StatusFailed, input},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runner.Run(t.Context(), sandbox.Request{Item: input, Code: `function process(item, ctx) return ` + tc.values + ` end`})
			want := sandbox.Result{Status: tc.status, Output: tc.output, Error: tc.message}
			requireResult(t, got, want)
		})
	}
}

func TestRunEmptyCode(t *testing.T) {
	input := item.Item{Categories: nil}
	for _, code := range []string{"", "\t \n"} {
		got := (sandbox.Runner{}).Run(t.Context(), sandbox.Request{Item: input, Code: code})
		requireResult(t, got, sandbox.Result{Status: item.StatusProcessed, Output: input})
	}
}

func TestRunScriptErrors(t *testing.T) {
	input := testItem()
	runner := sandbox.Runner{Limits: sandbox.DefaultLimits}
	cases := []struct{ name, code, prefix string }{
		{"explicit error", "function process(item, ctx)\n error('x')\nend", "script:2: x"},
		{"runtime error", "function process(item, ctx)\n return missing.field\nend", "script:2:"},
		{"non-string error", `function process(item, ctx) error(true) end`, "true"},
		{"compile error", `for i = 1, 2 do i = 1 end`, "script:1:"},
		{"missing process", `process = 1`, "process is missing"},
		{"oversized code", strings.Repeat(" ", sandbox.MaxCodeBytes+1), "script exceeds 256 KiB"},
		{"cyclic table", `function process(item, ctx) item.categories = {item}; return item end`, "wrong field type: categories"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runner.Run(t.Context(), sandbox.Request{Item: input, Code: tc.code})
			if got.Status != item.StatusFailed || !reflect.DeepEqual(got.Output, input) || !strings.HasPrefix(got.Error, tc.prefix) {
				t.Fatalf("Run() = %+v, want failed with original item and error starting %q", got, tc.prefix)
			}
		})
	}
}

func TestRunCapsErrorAtRuneBoundary(t *testing.T) {
	runner := sandbox.Runner{Limits: sandbox.DefaultLimits}
	got := runner.Run(t.Context(), sandbox.Request{Code: `function process() error(string.rep("€", 3000)) end`})
	if got.Status != item.StatusFailed || !strings.HasPrefix(got.Error, "script:1: €") ||
		len(got.Error) > 4096 || len(got.Error) < 4094 || !utf8.ValidString(got.Error) {
		t.Fatalf("Run() status = %s, error length = %d, valid UTF-8 = %t", got.Status, len(got.Error), utf8.ValidString(got.Error))
	}
}

func TestRunResourceLimits(t *testing.T) {
	input := testItem()
	cases := []struct {
		name, code, message string
		limits              sandbox.Limits
	}{
		{"CPU", `while true do end`, "CPU step limit exceeded", sandbox.Limits{CPU: 10_000, Memory: 1 << 20, Timeout: time.Second}},
		{"memory", `item.content = string.rep("x", 2^20); return item`, "memory limit exceeded",
			sandbox.Limits{CPU: 10_000_000, Memory: 256 << 10, Timeout: time.Second}},
		{"time", `while true do end`, "time limit exceeded (0.03 s)", sandbox.Limits{CPU: 1 << 50, Memory: 1 << 20, Timeout: 30 * time.Millisecond}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code := `function process(item, ctx) ` + tc.code + ` end`
			got := (sandbox.Runner{Limits: tc.limits}).Run(t.Context(), sandbox.Request{Item: input, Code: code})
			requireResult(t, got, sandbox.Result{Status: item.StatusFailed, Output: input, Error: tc.message})
		})
	}
}

func TestRunAlreadyCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	input := testItem()
	runner := sandbox.Runner{Limits: sandbox.DefaultLimits}
	got := runner.Run(ctx, sandbox.Request{Code: keepItem, Item: input})
	requireResult(t, got, sandbox.Result{Status: item.StatusFailed, Output: input, Error: context.Canceled.Error()})
}

func TestRunUsesEarlierDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()

	limits := sandbox.Limits{CPU: 1 << 50, Memory: 1 << 20, Timeout: time.Second}
	input := testItem()
	got := (sandbox.Runner{Limits: limits}).Run(ctx, sandbox.Request{
		Item: input,
		Code: `function process() while true do end end`,
	})
	if !strings.HasPrefix(got.Error, "time limit exceeded (0.") {
		t.Fatalf("Run() error = %q, want time limit below one second", got.Error)
	}

	requireResult(t, got, sandbox.Result{Status: item.StatusFailed, Output: input, Error: got.Error})
}

func TestCheck(t *testing.T) {
	runner := sandbox.Runner{}
	cases := []struct{ name, code, prefix string }{
		{"valid", `assert(ctx == nil); function process() error("body must not run") end`, ""},
		{"syntax", "\nlocal = 1", "script:2:"},
		{"compile error", `for i = 1, 2 do i = 1 end`, "script:1:"},
		{"missing", `local function process() end`, "process is missing"},
		{"runtime error", `error("top-level failure")`, "script:1: top-level failure"},
		{"CPU", `while true do end`, "CPU step limit exceeded"},
		{"oversized", strings.Repeat(" ", sandbox.MaxCodeBytes+1), "script exceeds 256 KiB"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := runner.Check(tc.code)
			if tc.prefix == "" {
				if err != nil {
					t.Fatal(err)
				}

				return
			}

			var appErr *apperr.Error
			if !errors.As(err, &appErr) || appErr.Code != apperr.CodeScript || !strings.HasPrefix(appErr.Message, tc.prefix) {
				t.Fatalf("Check() = %v, want script error starting %q", err, tc.prefix)
			}
		})
	}
}

func TestRunConcurrent(t *testing.T) {
	runner := sandbox.Runner{Limits: sandbox.DefaultLimits}
	for i := range 8 {
		t.Run(string(rune('a'+i)), func(t *testing.T) {
			t.Parallel()
			input := testItem()
			input.Title = t.Name()
			code := `assert(marker == nil); marker = true
function process(item, ctx) ctx.log(item.title); return item end`
			got := runner.Run(t.Context(), sandbox.Request{Item: input, Code: code})
			requireResult(t, got, sandbox.Result{Status: item.StatusProcessed, Output: input, Logs: []string{input.Title}})
		})
	}
}

func requireResult(t *testing.T, got, want sandbox.Result) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Run() = %+v, want %+v", got, want)
	}
}
