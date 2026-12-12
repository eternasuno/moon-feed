package luavalue_test

import (
	"errors"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	rt "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
)

func TestRoundTrip(t *testing.T) {
	for _, test := range []struct {
		name string
		lua  string
		want any
	}{
		{"nil", `return nil`, nil},
		{"boolean", `return false`, false},
		{"integer", `return 9007199254740993`, int64(9007199254740993)},
		{"float", `return 1.0`, 1.0},
		{"exponent", `return 1e300`, 1e300},
		{"string", `return "a\n雪"`, "a\n雪"},
		{"empty table", `return {}`, []any{}},
		{"nested tables", `return {items = {[3] = {}, [1] = 7, [2] = {rate = 2.0}}}`,
			map[string]any{"items": []any{int64(7), map[string]any{"rate": 2.0}, []any{}}}},
		{"shared table", `local item = {true}; return {item, item}`, []any{[]any{true}, []any{true}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			converted := assertGoValue(t, evalLua(t, test.lua), test.want)
			encoded, err := luavalue.Encode(converted)
			if err != nil {
				t.Fatal(err)
			}

			decoded, err := luavalue.Decode(encoded)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(decoded, test.want) {
				t.Fatalf("Decode(%s) = %#v (%T), want %#v (%T)", encoded, decoded, decoded, test.want, test.want)
			}

			assertGoValue(t, luavalue.ToLua(decoded), test.want)
		})
	}
}

func TestToGoRejectsInvalidLua(t *testing.T) {
	for _, test := range []struct {
		name string
		lua  string
		want string
	}{
		{"NaN", `return {score = 0/0}`, ".score: non-finite float"},
		{"infinity", `return {score = 1/0}`, ".score: non-finite float"},
		{"invalid UTF-8 value", `return {text = "\255"}`, ".text: invalid UTF-8 string"},
		{"invalid UTF-8 key", `return {obj = {["\255"] = true}}`, ".obj: invalid UTF-8 map key"},
		{"sparse array", `return {items = {[1] = 1, [2] = 2, [4] = 4}}`, ".items[3]: sparse array"},
		{"large sparse index", `return {items = {[9223372036854775807] = true}}`, ".items[1]: sparse array"},
		{"nonpositive array key", `return {items = {[0] = 1}}`, ".items[0]: sparse array"},
		{"mixed keys", `return {items = {true, other = false}}`, ".items: mixed keys"},
		{"non-string key", `return {obj = {[true] = 1}}`, ".obj: invalid table key"},
		{"fractional key", `return {obj = {[1.5] = 1}}`, ".obj: invalid table key"},
		{"cycle", `local x = {}; x.self = x; return x`, ".self: cycle"},
		{"function", `return {items = {false, function() end}}`, ".items[2]: unsupported function"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := luavalue.ToGo(evalLua(t, test.lua), 1024)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ToGo error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestToGoDepth(t *testing.T) {
	for _, test := range []struct {
		depth int
		want  string
	}{
		{64, ""},
		{65, strings.Repeat("[1]", 64) + ": nesting depth exceeds 64"},
	} {
		value := rt.NilValue
		for range test.depth {
			table := rt.NewTable()
			table.Set(rt.IntValue(1), value)
			value = rt.TableValue(table)
		}

		_, err := luavalue.ToGo(value, 1024)
		if test.want == "" {
			if err != nil {
				t.Fatalf("depth %d: %v", test.depth, err)
			}

			continue
		}

		if err == nil || err.Error() != test.want {
			t.Fatalf("depth %d: error = %v, want %q", test.depth, err, test.want)
		}
	}
}

func TestToGoBudget(t *testing.T) {
	value := evalLua(t, `return {"\n", {["<"] = 1.0}}`)
	want := []any{"\n", map[string]any{"<": 1.0}}
	encoded, err := luavalue.Encode(want)
	if err != nil {
		t.Fatal(err)
	}

	got, err := luavalue.ToGo(value, len(encoded))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ToGo at budget = (%#v, %v), want %#v", got, err, want)
	}

	got, err = luavalue.ToGo(value, len(encoded)-1)
	if got != nil || !errors.Is(err, luavalue.ErrTooLarge) {
		t.Fatalf("ToGo over budget = (%#v, %v), want nil and ErrTooLarge", got, err)
	}

	got, err = luavalue.ToGo(rt.StringValue("large"), 1)
	if got != nil || !errors.Is(err, luavalue.ErrTooLarge) {
		t.Fatalf("ToGo scalar over budget = (%#v, %v), want nil and ErrTooLarge", got, err)
	}
}

func TestToGoStopsBeforeExpandingSharedTables(t *testing.T) {
	// The small graph represents 16^10 copies of the same leaf if fully expanded.
	value := evalLua(t, `
		local value = {"a large shared value", "another shared value"}
		for depth = 1, 10 do
			local parent = {}
			for index = 1, 16 do parent[index] = value end
			value = parent
		end
		return value
	`)
	_, err := luavalue.ToGo(value, 4096)
	if !errors.Is(err, luavalue.ErrTooLarge) {
		t.Fatalf("ToGo error = %v, want ErrTooLarge", err)
	}
}

func TestDecodeOutOfRangeIntegerAsFloat(t *testing.T) {
	for input, want := range map[string]float64{
		"9223372036854775808":  9223372036854775808.0,
		"-9223372036854775809": -9223372036854775809.0,
	} {
		if got, err := luavalue.Decode([]byte(input)); err != nil || got != want {
			t.Errorf("Decode(%q) = %v, %v, want %v", input, got, err, want)
		}
	}
}

func TestDecodeDropsArrayNulls(t *testing.T) {
	got, err := luavalue.Decode([]byte(`[null, 1, null, {"a": [null], "b": null}, null]`))
	want := []any{int64(1), map[string]any{"a": []any{}, "b": nil}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Decode = %#v, %v, want %#v", got, err, want)
	}
}

func TestDecodeDepth(t *testing.T) {
	withinLimit := strings.Repeat("[", 64) + `"\"\\` + strings.Repeat("[{", 65) + `"` + strings.Repeat("]", 64)
	tooDeep := "[" + withinLimit + "]"
	if _, err := luavalue.Decode([]byte(withinLimit)); err != nil {
		t.Fatalf("Decode at depth 64: %v", err)
	}

	for name, input := range map[string]string{
		"depth 65":      tooDeep,
		"duplicate key": `{"a":` + tooDeep + `,"a":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := luavalue.Decode([]byte(input))
			if err == nil || err.Error() != "nesting depth exceeds 64" {
				t.Fatalf("Decode error = %v, want nesting depth exceeds 64", err)
			}
		})
	}
}

func TestJSONErrors(t *testing.T) {
	for _, input := range []string{"1 true", "{", "1e500"} {
		if _, err := luavalue.Decode([]byte(input)); err == nil {
			t.Errorf("Decode(%q) succeeded", input)
		}
	}

	for _, input := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := luavalue.Encode(input); err == nil {
			t.Errorf("Encode(%v) succeeded", input)
		}
	}
}

func assertGoValue(t *testing.T, input rt.Value, want any) any {
	t.Helper()
	got, err := luavalue.ToGo(input, 1024)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ToGo = (%#v (%T), %v), want %#v (%T)", got, got, err, want, want)
	}

	return got
}

func evalLua(t *testing.T, source string) rt.Value {
	t.Helper()
	runtime := rt.New(io.Discard)
	t.Cleanup(func() {
		var err error
		runtime.Close(&err)
		if err != nil {
			t.Errorf("close Lua runtime: %v", err)
		}
	})
	chunk, err := runtime.CompileAndLoadLuaChunk("test", []byte(source), rt.NilValue)
	if err != nil {
		t.Fatal(err)
	}

	value, err := rt.Call1(runtime.MainThread(), rt.FunctionValue(chunk))
	if err != nil {
		t.Fatal(err)
	}

	return value
}
