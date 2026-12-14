package sandbox

import (
	"fmt"
	"strings"

	"github.com/arnodel/golua/lib/base"
	"github.com/arnodel/golua/lib/mathlib"
	"github.com/arnodel/golua/lib/packagelib"
	"github.com/arnodel/golua/lib/stringlib"
	"github.com/arnodel/golua/lib/tablelib"
	"github.com/arnodel/golua/lib/utf8lib"
	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/fingerprint"
)

const safeFlags = lua.ComplyCpuSafe | lua.ComplyMemSafe | lua.ComplyIoSafe | lua.ComplyTimeSafe

func environment(r *lua.Runtime) *lua.Table {
	base.Load(r)
	env := r.NewTable()
	for _, name := range [...]string{
		"assert", "error", "ipairs", "pairs", "next", "select", "tonumber",
		"tostring", "type", "rawequal", "rawlen", "rawget", "rawset",
	} {
		r.SetEnv(env, name, r.GlobalEnv().Get(lua.StringValue(name)))
	}

	for _, lib := range [...]packagelib.Loader{
		stringlib.LibLoader, tablelib.LibLoader, mathlib.LibLoader, utf8lib.LibLoader,
	} {
		// These loaders have no cleanup callbacks.
		value, _ := lib.Load(r)
		r.SetEnv(env, lib.Name, value)
	}

	r.SetEnv(env.Get(lua.StringValue("string")).AsTable(), "dump", lua.NilValue)

	return env
}

func (run *execution) luaContext(r *lua.Runtime) *lua.Table {
	ctx, http, html, json := r.NewTable(), r.NewTable(), r.NewTable(), r.NewTable()
	timeLib, llm := r.NewTable(), r.NewTable()
	lua.SolemnlyDeclareCompliance(safeFlags,
		r.SetEnvGoFunc(ctx, "feeds", run.luaFeeds, 0, false),
		r.SetEnvGoFunc(ctx, "log", run.luaLog, 0, true),
		r.SetEnvGoFunc(ctx, "cache", run.luaCache, 2, false),
		r.SetEnvGoFunc(ctx, "hash", luaHash, 0, true),
		r.SetEnvGoFunc(ctx, "sleep", run.luaSleep, 1, false),
		r.SetEnvGoFunc(http, "fetch", run.luaFetch, 2, false),
		r.SetEnvGoFunc(http, "unblock", run.luaUnblock, 2, false),
		r.SetEnvGoFunc(html, "select", run.luaSelect, 4, false),
		r.SetEnvGoFunc(html, "extract", luaExtract, 2, false),
		r.SetEnvGoFunc(json, "decode", luaJSONDecode, 1, false),
		r.SetEnvGoFunc(json, "encode", run.luaJSONEncode, 1, false),
		r.SetEnvGoFunc(timeLib, "now", run.luaNow, 0, false),
		r.SetEnvGoFunc(timeLib, "parse", run.luaTimeParse, 3, false),
		r.SetEnvGoFunc(llm, "generate", run.luaLLM, 2, false),
		r.SetEnvGoFunc(llm, "decide", run.luaDecide, 3, false),
	)
	r.SetEnv(ctx, "http", lua.TableValue(http))
	r.SetEnv(ctx, "html", lua.TableValue(html))
	r.SetEnv(ctx, "json", lua.TableValue(json))
	r.SetEnv(ctx, "time", lua.TableValue(timeLib))
	r.SetEnv(ctx, "llm", lua.TableValue(llm))

	return ctx
}

func luaHash(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	args := c.Etc()
	t.RequireBytes(len(args) * 24)
	values := make([]*string, len(args))
	for i, arg := range args {
		if arg.IsNil() {
			continue
		}

		text, ok := arg.TryString()
		if !ok {
			return nil, fmt.Errorf("ctx.hash argument %d must be a string or nil", i+1)
		}

		t.RequireCPU(1 + uint64(len(text))/64)
		values[i] = &text
	}

	hash := fingerprint.Hash(values...)
	t.RequireBytes(len(hash))

	return c.PushingNext1(t.Runtime, lua.StringValue(hash)), nil
}

func (run *execution) luaNow(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	return c.PushingNext1(t.Runtime, lua.IntValue(run.host.Now())), nil
}

func (run *execution) luaLog(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	if run.truncated {
		return c.Next(), nil
	}

	if run.logLines >= run.limits.LogLines {
		run.truncateLog()

		return c.Next(), nil
	}

	var line strings.Builder
	for i, arg := range c.Etc() {
		t.RequireCPU(1)
		text, err := base.ToString(t, arg)
		if err != nil {
			return nil, err
		}

		if i > 0 {
			line.WriteByte(' ')
		}

		if len(text) > run.limits.LogBytes-run.logBytes-line.Len() {
			run.truncateLog()

			return c.Next(), nil
		}

		t.RequireBytes(len(text) + 1)
		line.WriteString(text)
	}

	run.logBytes, run.logLines = run.logBytes+line.Len(), run.logLines+1
	run.host.Log(line.String())

	return c.Next(), nil
}

func (run *execution) truncateLog() {
	run.truncated = true
	run.host.Log("log truncated")
}
