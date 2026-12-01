package luaprobe

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/arnodel/golua/lib/base"
	"github.com/arnodel/golua/lib/mathlib"
	"github.com/arnodel/golua/lib/packagelib"
	"github.com/arnodel/golua/lib/stringlib"
	"github.com/arnodel/golua/lib/tablelib"
	"github.com/arnodel/golua/lib/utf8lib"
	lua "github.com/arnodel/golua/runtime"
)

var feedLimits = lua.RuntimeResources{Cpu: 100_000, Memory: 256 << 10, Millis: 2_000}

var baseAllowlist = []string{
	"assert", "error", "ipairs", "pairs", "next", "select", "tonumber",
	"tostring", "type", "rawequal", "rawlen", "rawget", "rawset",
}

func runLua(t *testing.T, source string, limits lua.RuntimeResources) error {
	t.Helper()
	r := lua.New(io.Discard)
	t.Cleanup(func() {
		var err error
		r.Close(&err)
		if err != nil {
			t.Errorf("close Lua runtime: %v", err)
		}
	})

	base.Load(r)
	env := lua.NewTable()
	for _, name := range baseAllowlist {
		luaValue := r.GlobalEnv().Get(lua.StringValue(name))
		r.SetEnv(env, name, luaValue)
	}

	for _, library := range []packagelib.Loader{
		stringlib.LibLoader,
		tablelib.LibLoader,
		mathlib.LibLoader,
		utf8lib.LibLoader,
	} {
		value, cleanup := library.Load(r)
		if cleanup != nil {
			t.Cleanup(cleanup)
		}

		r.SetEnv(env, library.Name, value)
	}

	if stringLib, ok := env.Get(lua.StringValue("string")).TryTable(); ok {
		stringLib.Set(lua.StringValue("dump"), lua.NilValue)
	}

	// Compile outside the limited context: golua v0.4.1 releases AST memory
	// twice when compilation fails after parsing and panics if a memory limit
	// is active (TestCompileErrorUnderMemoryLimitPanics).
	unit, _, err := r.CompileLuaChunk(t.Name(), []byte(source))
	if err != nil {
		return err
	}

	thread := r.MainThread()
	_, err = thread.CallContext(lua.RuntimeContextDef{
		HardLimits:    limits,
		RequiredFlags: lua.ComplyCpuSafe | lua.ComplyMemSafe | lua.ComplyIoSafe | lua.ComplyTimeSafe,
	}, func() error {
		chunk := r.LoadLuaUnit(unit, lua.TableValue(env))

		return lua.Call(thread, lua.FunctionValue(chunk), nil, lua.NewTerminationWith(thread.CurrentCont(), 0, false))
	})

	return err
}

// TestCompileErrorUnderMemoryLimitPanics documents the golua bug worked
// around in runLua. When it starts failing, the bug is fixed upstream and the
// sandbox may compile inside the limited context again.
func TestCompileErrorUnderMemoryLimitPanics(t *testing.T) {
	r := lua.New(io.Discard)
	defer func() {
		if recover() == nil {
			t.Error("compile error under a memory limit did not panic; golua fixed the double release")
		}
	}()

	_, _ = r.MainThread().CallContext(lua.RuntimeContextDef{
		HardLimits: lua.RuntimeResources{Memory: 1 << 20},
	}, func() error {
		_, err := r.CompileAndLoadLuaChunk("script", []byte(`for i = 1, 2 do i = 1 end`), lua.NilValue)

		return err
	})
}

func TestFeedScript(t *testing.T) {
	err := runLua(t, `
local function process(item)
  local count <const> = math.floor(200.5)
  local text = string.rep("月", count)
  assert(utf8.len(text) == count)
  item.title = table.concat({ "月球上的", "新发现" })
  item.content = "<p>月球报道</p>"
  return item
end

local result = process({ link = "https://example.invalid/article", title = "原标题" })
assert(type(result) == "table", "feed result must be an item table")
assert(result.title == "月球上的新发现", "unexpected item title")
assert(result.content == "<p>月球报道</p>", "unexpected item content")
assert(result.link == "https://example.invalid/article", "unexpected item link")
`, feedLimits)
	if err != nil {
		t.Fatalf("run feed script: %v", err)
	}
}

func TestForbiddenGlobalsAreAbsent(t *testing.T) {
	err := runLua(t, `
assert(io == nil, "io is visible")
assert(os == nil, "os is visible")
assert(debug == nil, "debug is visible")
assert(package == nil, "package is visible")
assert(require == nil, "require is visible")
assert(load == nil, "load is visible")
assert(loadfile == nil, "loadfile is visible")
assert(dofile == nil, "dofile is visible")
assert(collectgarbage == nil, "collectgarbage is visible")
assert(coroutine == nil, "coroutine is visible")
assert(_G == nil, "_G is visible")
assert(pcall == nil, "pcall is visible")
assert(xpcall == nil, "xpcall is visible")
assert(setmetatable == nil, "setmetatable is visible")
assert(getmetatable == nil, "getmetatable is visible")
assert(print == nil, "print is visible")
assert(string.dump == nil, "string.dump is visible")
`, feedLimits)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAllowedBaseFunctions(t *testing.T) {
	err := runLua(t, `
local t = { 3, 1, 2, x = "y" }
local n = 0
for _, v in ipairs(t) do n = n + v end
assert(n == 6)
local keys = 0
for _ in pairs(t) do keys = keys + 1 end
assert(keys == 4)
assert(next({}) == nil)
assert(select("#", 1, 2, 3) == 3)
assert(tonumber("42") == 42 and tostring(7) == "7" and type(t) == "table")
assert(rawequal(t, t) and rawlen(t) == 3 and rawget(t, "x") == "y")
rawset(t, "z", 1)
assert(t.z == 1)
assert(utf8.len("月球") == 2)
`, feedLimits)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLua55Semantics(t *testing.T) {
	t.Run("for-loop variable is read-only", func(t *testing.T) {
		err := runLua(t, `for i = 1, 2 do i = i + 1 end`, feedLimits)
		if err == nil {
			t.Fatal("assigning a for-loop variable compiled, want a compile error")
		}
	})

	t.Run("global declaration", func(t *testing.T) {
		err := runLua(t, `
global process, assert
function process() return 1 end
assert(process() == 1)
`, feedLimits)
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestResourceLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		limits lua.RuntimeResources
		prefix string
	}{
		{
			name:   "CPU",
			script: `while true do end`,
			limits: lua.RuntimeResources{Cpu: 50_000, Millis: 2_000},
			prefix: "CPU limit",
		},
		{
			name: "memory table growth",
			script: `
local values = {}
for i = 1, 16384 do
  values[i] = i
end
return values
`,
			limits: lua.RuntimeResources{Memory: 96 << 10, Millis: 2_000},
			prefix: "memory limit",
		},
		{
			name:   "memory long string",
			script: `return string.rep("x", 2 * 1024 * 1024)`,
			limits: lua.RuntimeResources{Memory: 96 << 10, Millis: 2_000},
			prefix: "memory limit",
		},
		{
			name:   "wall time",
			script: `while true do end`,
			limits: lua.RuntimeResources{Cpu: 100_000_000, Millis: 25},
			prefix: "time limit",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := runLua(t, tc.script, tc.limits)
			var termination lua.ContextTerminationError
			if !errors.As(err, &termination) {
				t.Fatalf("Lua error = %v, want ContextTerminationError", err)
			}

			if !strings.HasPrefix(termination.Error(), tc.prefix) {
				t.Errorf("termination = %q, want prefix %q", termination.Error(), tc.prefix)
			}
		})
	}
}
