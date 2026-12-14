package sandbox_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func TestJSONDecodesValues(t *testing.T) {
	code := `
		local v = ctx.json.decode('{"items":[{"id":1,"title":"A"}],"ratio":0.5,"ok":true,"gone":null,"big":18446744073709551616}')
		return {
			id = v.items[1].id, title = v.items[1].title, ratio = v.ratio, ok = v.ok,
			gone = v.gone == nil, big = v.big, top = ctx.json.decode("null") == nil,
			compact = ctx.json.decode("[null,1,null,2]"),
		}`
	result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
	want := map[string]any{
		"id": int64(1), "title": "A", "ratio": 0.5, "ok": true,
		"gone": true, "big": 18446744073709551616.0, "top": true,
		"compact": []any{int64(1), int64(2)},
	}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}
}

func TestJSONDecodeReturnsOrdinaryFailures(t *testing.T) {
	cases := map[string]string{
		`"{bad"`:                         "invalid JSON",
		`"[1] [2]"`:                      "invalid JSON: trailing data",
		`string.rep(" ", (5 << 20) + 1)`: "json too large",
	}
	for arg, want := range cases {
		t.Run(want, func(t *testing.T) {
			code := `local v, err = ctx.json.decode(` + arg + `) return {missing = v == nil, err = err}`
			result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
			value, _ := result.Value.(map[string]any)
			message, _ := value["err"].(string)
			if result.Err != nil || value["missing"] != true || !strings.HasPrefix(message, want) {
				t.Fatalf("Run = %+v, want err starting with %q", result, want)
			}
		})
	}
}

func TestJSONDecodeAcceptsInputAtSizeLimit(t *testing.T) {
	code := `
		local value = assert(ctx.json.decode("1" .. string.rep(" ", (5 << 20) - 1)))
		return {value}`
	result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
	want := []any{int64(1)}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}
}

func TestJSONEncodesValues(t *testing.T) {
	code := `return {
		object = ctx.json.encode({b = 1, a = {1.5, "x", false}}),
		empty = ctx.json.encode({}),
		null = ctx.json.encode(nil),
		round = ctx.json.decode(ctx.json.encode({n = 3, f = 2.0})).f,
	}`
	result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
	want := map[string]any{
		"object": `{"a":[1.5,"x",false],"b":1}`, "empty": "[]", "null": "null", "round": 2.0,
	}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}
}

func TestJSONRejectsInvalidArguments(t *testing.T) {
	cases := map[string]string{
		`ctx.json.decode()`:                          "bad argument",
		`ctx.json.decode(1)`:                         "ctx.json.decode requires a string",
		`ctx.json.encode()`:                          "bad argument",
		`ctx.json.encode({ctx.log})`:                 "ctx.json.encode: [1]: unsupported function",
		`local t = {} t.self = t ctx.json.encode(t)`: "ctx.json.encode: .self: cycle",
		`ctx.json.encode({1, nil, 3})`:               "sparse array",
		`ctx.json.encode({1, a = 2})`:                "mixed keys",
		`ctx.json.encode(0/0)`:                       "non-finite float",
	}
	for call, want := range cases {
		t.Run(call, func(t *testing.T) {
			assertError(t, sandbox.Run(t.Context(), call+" return {}", &fakeHost{}, sandbox.DefaultLimits).Err, want)
		})
	}
}
