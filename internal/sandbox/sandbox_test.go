package sandbox

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/item"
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
	runner := Runner{Limits: DefaultLimits}
	cases := []struct {
		name, values, message string
		status                item.Status
		output                item.Item
	}{
		{"unchanged", `item`, "", item.StatusProcessed, input},
		{"partial", `{title = "A"}`, "", item.StatusProcessed, item.Item{Title: "A", Categories: []string{}}},
		{"first return", `nil, item`, "", item.StatusFiltered, input},
		{"non-table", `"skip"`, "must return an item or nil", item.StatusFailed, input},
		{"empty table", `{}`, "title and description both empty", item.StatusFailed, input},
		{"sequence root", `{"A"}`, "must return an item or nil", item.StatusFailed, input},
		{"sparse sequence", `{title = "A", categories = {[1] = "a", [3] = "b"}}`, "wrong field type: categories", item.StatusFailed, input},
		{"non-string key", `{title = "A", [2] = true}`, "unknown field: [2]", item.StatusFailed, input},
		{"function field", `{title = function() end}`, "wrong field type: title", item.StatusFailed, input},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runner.Run(t.Context(), Request{Item: input, Code: `function process(item, ctx) return ` + tc.values + ` end`})
			want := Result{Status: tc.status, Output: tc.output, Error: tc.message}
			requireResult(t, got, want)
		})
	}
}

func TestRunEmptyCode(t *testing.T) {
	input := item.Item{Categories: nil}
	for _, code := range []string{"", "\t \n"} {
		got := (Runner{}).Run(t.Context(), Request{Item: input, Code: code})
		requireResult(t, got, Result{Status: item.StatusProcessed, Output: input})
	}
}

func TestRunScriptErrors(t *testing.T) {
	input := testItem()
	runner := Runner{Limits: DefaultLimits}
	cases := []struct {
		name, code, message string
		exact               bool
	}{
		{"explicit error", "function process(item, ctx)\n error('x')\nend", "script:2: x", false},
		{"level zero error", `function process(item, ctx) error("全文暂不可用", 0) end`, "全文暂不可用", true},
		{"runtime error", "function process(item, ctx)\n return missing.field\nend", "script:2:", false},
		{"non-string error", `function process(item, ctx) error(true) end`, "true", false},
		{"compile error", `for i = 1, 2 do i = 1 end`, "script:1:", false},
		{"missing process", `process = 1`, "process is missing", false},
		{"oversized code", strings.Repeat(" ", MaxCodeBytes+1), "script exceeds 256 KiB", false},
		{"cyclic table", `function process(item, ctx) item.categories = {item}; return item end`, "wrong field type: categories", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runner.Run(t.Context(), Request{Item: input, Code: tc.code})
			if tc.exact {
				requireResult(t, got, Result{Status: item.StatusFailed, Output: input, Error: tc.message})
				return
			}

			if got.Status != item.StatusFailed || !reflect.DeepEqual(got.Output, input) || !strings.HasPrefix(got.Error, tc.message) {
				t.Fatalf("Run() = %+v, want failed with original item and error starting %q", got, tc.message)
			}
		})
	}
}

func TestRunCapsErrorAtRuneBoundary(t *testing.T) {
	runner := Runner{Limits: DefaultLimits}
	got := runner.Run(t.Context(), Request{Code: `function process() error(string.rep("€", 3000)) end`})
	if got.Status != item.StatusFailed || !strings.HasPrefix(got.Error, "script:1: €") ||
		len(got.Error) > 4096 || len(got.Error) < 4094 || !utf8.ValidString(got.Error) {
		t.Fatalf("Run() status = %s, error length = %d, valid UTF-8 = %t", got.Status, len(got.Error), utf8.ValidString(got.Error))
	}
}

func TestRunResourceLimits(t *testing.T) {
	input := testItem()
	cases := []struct {
		name, code, message string
		limits              Limits
	}{
		{"CPU", `while true do end`, "CPU step limit exceeded", Limits{CPU: 10_000, Memory: 1 << 20, Timeout: time.Second}},
		{"memory", `item.content = string.rep("x", 2^20); return item`, "memory limit exceeded",
			Limits{CPU: 10_000_000, Memory: 256 << 10, Timeout: time.Second}},
		{"time", `while true do end`, "time limit exceeded (0.03 s)", Limits{CPU: 1 << 50, Memory: 1 << 20, Timeout: 30 * time.Millisecond}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code := `function process(item, ctx) ` + tc.code + ` end`
			got := (Runner{Limits: tc.limits}).Run(t.Context(), Request{Item: input, Code: code})
			requireResult(t, got, Result{Status: item.StatusFailed, Output: input, Error: tc.message})
		})
	}
}

func TestRunAlreadyCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	input := testItem()
	runner := Runner{Limits: DefaultLimits}
	got := runner.Run(ctx, Request{Code: keepItem, Item: input})
	requireResult(t, got, Result{Status: item.StatusFailed, Output: input, Error: context.Canceled.Error()})
}

func TestRunUsesEarlierDeadline(t *testing.T) {
	for _, tc := range []struct {
		name          string
		parentTimeout time.Duration
		wantMillis    uint64
	}{
		{"parent deadline", 250 * time.Millisecond, 250},
		{"configured timeout", 2 * time.Second, 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), tc.parentTimeout)
				defer cancel()

				limits := Limits{CPU: 10_000, Memory: 1 << 20, Timeout: time.Second}
				var millis uint64
				err := execute(ctx, keepItem, limits, func(thread *lua.Thread, _ lua.Value) error {
					millis = thread.HardLimits().Millis
					return nil
				})
				if err != nil || millis != tc.wantMillis {
					t.Fatalf("VM time limit = %d ms, execute error = %v; want %d ms, nil", millis, err, tc.wantMillis)
				}
			})
		})
	}
}

func TestCheck(t *testing.T) {
	runner := Runner{}
	cases := []struct{ name, code, prefix string }{
		{"valid", `assert(ctx == nil); function process() error("body must not run") end`, ""},
		{"syntax", "\nlocal = 1", "script:2:"},
		{"compile error", `for i = 1, 2 do i = 1 end`, "script:1:"},
		{"missing", `local function process() end`, "process is missing"},
		{"runtime error", `error("top-level failure")`, "script:1: top-level failure"},
		{"CPU", `while true do end`, "CPU step limit exceeded"},
		{"oversized", strings.Repeat(" ", MaxCodeBytes+1), "script exceeds 256 KiB"},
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
	runner := Runner{Limits: DefaultLimits}
	for i := range 8 {
		t.Run(string(rune('a'+i)), func(t *testing.T) {
			t.Parallel()
			input := testItem()
			input.Title = t.Name()
			code := `assert(marker == nil); marker = true
function process(item, ctx) ctx.log(item.title); return item end`
			got := runner.Run(t.Context(), Request{Item: input, Code: code})
			requireResult(t, got, Result{Status: item.StatusProcessed, Output: input, Logs: []string{input.Title}})
		})
	}
}

func requireResult(t *testing.T, got, want Result) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Run() = %+v, want %+v", got, want)
	}
}
