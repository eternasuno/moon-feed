package sandbox_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func TestCacheHitAndMiss(t *testing.T) {
	host := &fakeHost{}
	miss := `
		local original = {integer = 9223372036854775807, float = 1.0, items = {"x", false}}
		local stored = ctx.cache("key", function() return original end)
		assert(not rawequal(stored, original))
		assert(not rawequal(stored.items, original.items))
		assert(math.type(stored.float) == "float")
		return stored
	`
	hit := `return ctx.cache("key", function() error("cache miss") end)`
	want := map[string]any{"integer": int64(9223372036854775807), "float": float64(1), "items": []any{"x", false}}
	for _, code := range []string{miss, hit} {
		result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
		if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
			t.Fatalf("Run = %+v, want %v", result, want)
		}
	}

	if host.putCalls != 1 {
		t.Fatalf("cache writes = %d, want 1", host.putCalls)
	}
}

func TestCacheStoresFalseAndSkipsNil(t *testing.T) {
	host := &fakeHost{}
	code := `
		assert(ctx.cache("false", function() return false end) == false)
		assert(ctx.cache("false", function() error("false should be cached") end) == false)
		assert(ctx.cache("nil", function() return nil end) == nil)
		assert(ctx.cache("nil", function() return 42 end) == 42)
		return {}
	`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	if result.Err != nil || host.putCalls != 2 || string(host.cache["false"]) != "false" || string(host.cache["nil"]) != "42" {
		t.Fatalf("Run = %+v, cache = %q, writes = %d", result, host.cache, host.putCalls)
	}
}

func TestCacheErrorsDoNotWrite(t *testing.T) {
	for _, tc := range []struct{ name, code, message string }{
		{"function error", `ctx.cache("k", function() error("compute failed") end)`, "compute failed"},
		{"unsupported", `ctx.cache("k", function() return function() end end)`, "unsupported function"},
		{"non-finite", `ctx.cache("k", function() return 0/0 end)`, "non-finite float"},
		{"UTF-8", `ctx.cache("k", function() return string.char(255) end)`, "invalid UTF-8"},
		{"cycle", `ctx.cache("k", function() local a = {}; a.self = a; return a end)`, "cycle"},
		{"sparse", `ctx.cache("k", function() return {[3] = "x"} end)`, "sparse array"},
		{"mixed", `ctx.cache("k", function() return {x = 1, 2} end)`, "mixed"},
		{"number key", `ctx.cache(12, function() end)`, "key must be"},
		{"empty key", `ctx.cache("", function() end)`, "key must be"},
		{"long key", `ctx.cache(string.rep("x", 1025), function() end)`, "key must be"},
		{"invalid fn", `ctx.cache("k", false)`, "requires a function"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &fakeHost{}
			result := sandbox.Run(t.Context(), tc.code+"\nreturn {}", host, sandbox.DefaultLimits)
			assertError(t, result.Err, tc.message)
			if host.putCalls != 0 {
				t.Fatalf("cache writes = %d, want 0", host.putCalls)
			}
		})
	}
}

func TestCacheReturnsOriginalWhenNotStored(t *testing.T) {
	host := &fakeHost{full: true}
	code := `
		local original = {"123456"}
		local value = ctx.cache("k", function() return original end)
		assert(rawequal(original, value))
		return value
	`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	if result.Err != nil || !reflect.DeepEqual(result.Value, []any{"123456"}) {
		t.Fatalf("Run = %+v", result)
	}

	if host.putCalls != 1 || len(host.cache) != 0 {
		t.Fatalf("cache write attempts = %d, want 1, cache = %q", host.putCalls, host.cache)
	}
}

func TestCacheSkipsValueExceedingConversionBudget(t *testing.T) {
	host := &fakeHost{full: true}
	lim := sandbox.DefaultLimits
	lim.Memory = 64 << 10
	code := sharedTableOverBudget + `
		local value = ctx.cache("k", function() return original end)
		assert(rawequal(original, value))
		return { count = #value }
	`
	result := sandbox.Run(t.Context(), code, host, lim)
	want := map[string]any{"count": int64(32)}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}

	if host.putCalls != 0 {
		t.Fatalf("cache write attempts = %d, want 0", host.putCalls)
	}
}

func TestCachePropagatesDatabaseErrors(t *testing.T) {
	dbErr := errors.New("database unavailable")
	for _, host := range []*fakeHost{{getErr: dbErr}, {putErr: dbErr}} {
		result := sandbox.Run(t.Context(), `ctx.cache("key", function() return 1 end); return {}`, host, sandbox.DefaultLimits)
		if !errors.Is(result.Err, dbErr) {
			t.Fatalf("Run error = %v, want database error", result.Err)
		}
	}
}
