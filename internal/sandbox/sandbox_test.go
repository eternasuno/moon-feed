package sandbox_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eternasuno/moon-feed/internal/fingerprint"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

type fakeHost struct {
	feeds     []model.FeedData
	feedCalls int
	feedErr   error
	cache     map[string][]byte
	getErr    error
	putErr    error
	putCalls  int
	full      bool
	logs      []string
	now       int64
	panicNow  bool
	sleeps    []time.Duration
	sleep     func() error
	fetch     func(context.Context, model.FetchRequest) (model.FetchResponse, error)
	unblock   func(context.Context, model.UnblockRequest) (string, error)
	llm       func(context.Context, model.LLMRequest) (string, error)
	decide    func(context.Context, model.DecisionRequest) ([]byte, error)
}

func (h *fakeHost) Feeds(context.Context) ([]model.FeedData, error) {
	h.feedCalls++

	return h.feeds, h.feedErr
}

func (h *fakeHost) Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error) {
	return h.fetch(ctx, req)
}

func (h *fakeHost) Unblock(ctx context.Context, req model.UnblockRequest) (string, error) {
	return h.unblock(ctx, req)
}

func (h *fakeHost) LLM(ctx context.Context, req model.LLMRequest) (string, error) {
	return h.llm(ctx, req)
}

func (h *fakeHost) Decide(ctx context.Context, req model.DecisionRequest) ([]byte, error) {
	return h.decide(ctx, req)
}

func (h *fakeHost) CacheGet(_ context.Context, key string) ([]byte, bool, error) {
	data, found := h.cache[key]

	return data, found, h.getErr
}

func (h *fakeHost) CachePut(_ context.Context, key string, data []byte) (bool, error) {
	h.putCalls++
	if h.full || h.putErr != nil {
		return false, h.putErr
	}

	if h.cache == nil {
		h.cache = make(map[string][]byte)
	}

	h.cache[key] = data

	return true, nil
}

func (h *fakeHost) Log(line string) { h.logs = append(h.logs, line) }

func (h *fakeHost) Now() int64 {
	if h.panicNow {
		panic("clock panic")
	}

	return h.now
}

func (h *fakeHost) Sleep(_ context.Context, d time.Duration) error {
	h.sleeps = append(h.sleeps, d)
	if h.sleep != nil {
		return h.sleep()
	}

	return nil
}

func TestRunReturn(t *testing.T) {
	result := sandbox.Run(t.Context(), `return { answer = 42 }, false`, &fakeHost{}, sandbox.DefaultLimits)
	want := map[string]any{"answer": int64(42)}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}

	for _, code := range []string{`local answer = 42`, `return nil, {}`, `return 42`} {
		assertError(t, sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits).Err, "script must return a table")
	}
}

const sharedTableOverBudget = `
	local shared = { string.rep("x", 4096) }
	local original = {}
	for i = 1, 32 do original[i] = shared end
`

func TestRunReturnConversionExceedsMemoryBudget(t *testing.T) {
	lim := sandbox.DefaultLimits
	lim.Memory = 64 << 10
	result := sandbox.Run(t.Context(), sharedTableOverBudget+`return original`, &fakeHost{}, lim)
	assertError(t, result.Err, "convert script return within VM memory limit: value too large")
}

func TestCheckCompilesWithoutExecuting(t *testing.T) {
	if err := sandbox.Check(`error("must not execute")`); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func TestCompileErrors(t *testing.T) {
	for _, code := range []string{"local x = 1\nlocal = 2", "local x = 1\nfor i = 1, 2 do i = 1 end"} {
		assertError(t, sandbox.Check(code), "script:2:")
		assertError(t, sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits).Err, "script:2:")
	}
}

func TestRunCapsErrorText(t *testing.T) {
	for _, code := range []string{
		`error(string.rep("世", 5000), 0)`,
		`error(string.rep(string.char(128), 5000), 0)`,
	} {
		result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
		if result.Err == nil {
			t.Fatal("Run unexpectedly succeeded")
		}

		message := result.Err.Error()
		if len(message) > 4<<10 || !utf8.ValidString(message) || strings.Contains(message, "internal script engine error") {
			t.Fatalf("invalid error text of %d bytes", len(message))
		}
	}
}

func TestCanceledRun(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	host := &fakeHost{}
	result := sandbox.Run(ctx, `return ctx.feeds()`, host, sandbox.DefaultLimits)
	assertError(t, result.Err, "run deadline exceeded")
	if !errors.Is(result.Err, context.Canceled) || host.feedCalls != 0 {
		t.Fatalf("Run = %+v, feed calls = %d", result, host.feedCalls)
	}
}

func assertError(t *testing.T, err error, message string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), message) {
		t.Fatalf("error = %v, want %q", err, message)
	}
}

func TestAllowedEnvironment(t *testing.T) {
	code := `
		assert(pcall == nil and xpcall == nil)
		assert(setmetatable == nil and getmetatable == nil)
		assert(load == nil and os == nil and io == nil and _G == nil)
		assert(string.dump == nil and ("").dump == nil)
		assert(string.upper("a") == "A" and table.concat({"a"}) == "a")
		assert(math.abs(-1) == 1 and utf8.len("a") == 1)
		return {}
	`
	if result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits); result.Err != nil {
		t.Fatal(result.Err)
	}
}

func TestRunResourceLimits(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		lim := sandbox.DefaultLimits
		lim.Memory = 64 << 10
		result := sandbox.Run(t.Context(), `return {string.rep("x", 200000)}`, &fakeHost{}, lim)
		assertError(t, result.Err, "memory limit exceeded")
	})
	t.Run("host memory", func(t *testing.T) {
		lim := sandbox.DefaultLimits
		lim.Memory = 64 << 10
		title := strings.Repeat("x", 200000)
		host := &fakeHost{feeds: []model.FeedData{{Title: &title}}}
		result := sandbox.Run(t.Context(), `return ctx.feeds()`, host, lim)
		assertError(t, result.Err, "memory limit exceeded")
	})
}

func TestRunRecoversPanicAndKeepsLogs(t *testing.T) {
	host := &fakeHost{panicNow: true}
	result := sandbox.Run(t.Context(), `ctx.log("before"); return {ctx.time.now()}`, host, sandbox.DefaultLimits)
	assertError(t, result.Err, "internal script engine error: clock panic")
	if !reflect.DeepEqual(host.logs, []string{"before"}) {
		t.Fatalf("logs = %#v", host.logs)
	}
}

func TestFeedsReturnsFreshTables(t *testing.T) {
	pubDate := int64(1_700_000_000_123)
	title := "feed title"
	empty := ""
	host := &fakeHost{feeds: []model.FeedData{
		{ID: "s1", Name: "My feed", URL: "url", Title: &title, Items: []model.Item{
			{ID: "i1", Description: &empty, PubDate: &pubDate}, {ID: "i2"},
		}},
		{ID: "s2"},
	}}
	code := `
		local first = ctx.feeds()
		first[1].items[1].id = "changed"
		first[2] = nil
		local second = ctx.feeds()
		assert(not rawequal(first, second))
		assert(not rawequal(first[1], second[1]))
		assert(not rawequal(first[1].items[1], second[1].items[1]))
		assert(math.type(second[1].items[1].pub_date) == "integer")
		return second
	`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	want := []any{
		map[string]any{"id": "s1", "name": "My feed", "url": "url", "title": title, "items": []any{
			map[string]any{"id": "i1", "description": "", "pub_date": pubDate}, map[string]any{"id": "i2"},
		}},
		map[string]any{"id": "s2", "name": "", "url": "", "items": []any{}},
	}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) || host.feedCalls != 1 {
		t.Fatalf("Run = %+v, feed calls = %d, want %v and one fetch", result, host.feedCalls, want)
	}
}

func TestFeedsHostError(t *testing.T) {
	host := &fakeHost{feedErr: errors.New("upstream unavailable")}
	result := sandbox.Run(t.Context(), "local x = 1\nlocal feeds = ctx.feeds()\nreturn feeds", host, sandbox.DefaultLimits)
	assertError(t, result.Err, "script:2: upstream unavailable")
	if host.feedCalls != 1 {
		t.Fatalf("feed calls = %d, want 1", host.feedCalls)
	}
}

func TestHashAndNow(t *testing.T) {
	host := &fakeHost{now: 1_700_000_000_123}
	result := sandbox.Run(t.Context(), `return {ctx.hash(nil), ctx.hash(""), ctx.time.now()}`, host, sandbox.DefaultLimits)
	if result.Err != nil {
		t.Fatal(result.Err)
	}

	values, ok := result.Value.([]any)
	if !ok || !reflect.DeepEqual(values, []any{fingerprint.Hash(nil), fingerprint.Hash(new(string)), host.now}) {
		t.Fatalf("value = %#v", result.Value)
	}

	if values[0] == values[1] {
		t.Fatal("nil and empty string produced identical hashes")
	}

	result = sandbox.Run(t.Context(), `return {ctx.hash(42)}`, host, sandbox.DefaultLimits)
	assertError(t, result.Err, "must be a string or nil")
}

func TestLogTruncation(t *testing.T) {
	for _, tc := range []struct {
		name         string
		lines, bytes int
	}{
		{name: "lines", lines: 1, bytes: 100},
		{name: "bytes", lines: 100, bytes: len("prefix 3 false nil")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &fakeHost{}
			lim := sandbox.DefaultLimits
			lim.LogLines, lim.LogBytes = tc.lines, tc.bytes
			code := `ctx.log("prefix", 3, false, nil); ctx.log("next"); ctx.log("extra"); return {}`
			result := sandbox.Run(t.Context(), code, host, lim)
			want := []string{"prefix 3 false nil", "log truncated"}
			if result.Err != nil || !reflect.DeepEqual(host.logs, want) {
				t.Fatalf("Run = %+v, host logs = %#v, want %v", result, host.logs, want)
			}
		})
	}
}
