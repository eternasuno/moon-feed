package sandbox

import (
	"strings"

	"github.com/arnodel/golua/lib/base"
	"github.com/arnodel/golua/lib/mathlib"
	"github.com/arnodel/golua/lib/packagelib"
	"github.com/arnodel/golua/lib/stringlib"
	"github.com/arnodel/golua/lib/tablelib"
	"github.com/arnodel/golua/lib/utf8lib"
	lua "github.com/arnodel/golua/runtime"
)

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
		// These four golua loaders have no cleanup callback.
		value, _ := lib.Load(r)
		r.SetEnv(env, lib.Name, value)
	}

	r.SetEnv(env.Get(lua.StringValue("string")).AsTable(), "dump", lua.NilValue)

	return env
}

func luaContext(r *lua.Runtime, feed FeedInfo, logs *logBuffer) lua.Value {
	info := r.NewTable()
	setString(r, info, "name", feed.Name)
	setString(r, info, "title", feed.Title)
	setString(r, info, "link", feed.Link)
	if feed.URL != "" {
		setString(r, info, "url", feed.URL)
	}

	ctx := r.NewTable()
	r.SetEnv(ctx, "feed", lua.TableValue(info))
	lua.SolemnlyDeclareCompliance(safeFlags, r.SetEnvGoFunc(ctx, "log", logs.log, 0, true))

	return lua.TableValue(ctx)
}

type logBuffer struct {
	lines     []string
	lineLimit int
	remaining int
	truncated bool
}

func (b *logBuffer) log(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if b.truncated {
		return c.Next(), nil
	}

	if len(b.lines) >= b.lineLimit {
		b.truncate()
		return c.Next(), nil
	}

	var line strings.Builder
	for i, arg := range c.Etc() {
		t.RequireCPU(1)
		text, err := base.ToString(t, arg)
		if err != nil {
			return nil, err
		}

		separator := ""
		if i > 0 {
			separator = " "
		}

		if len(text) > b.remaining-line.Len()-len(separator) {
			b.truncate()

			return c.Next(), nil
		}

		t.RequireBytes(len(text) + len(separator))
		line.WriteString(separator)
		line.WriteString(text)
	}

	b.lines = append(b.lines, line.String())
	b.remaining -= line.Len()

	return c.Next(), nil
}

func (b *logBuffer) truncate() {
	b.lines = append(b.lines, "log truncated")
	b.truncated = true
}
