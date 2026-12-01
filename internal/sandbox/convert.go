package sandbox

import (
	"fmt"
	"unsafe"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/item"
)

func luaItem(r *lua.Runtime, it item.Item) lua.Value {
	table := r.NewTable()
	setString(r, table, "title", it.Title)
	setString(r, table, "link", it.Link)
	setString(r, table, "description", it.Description)
	setString(r, table, "content", it.Content)
	setString(r, table, "author", it.Author)
	setString(r, table, "pubDate", it.PubDate)

	categories := r.NewTable()
	for i, category := range it.Categories {
		r.RequireBytes(len(category))
		r.SetTable(categories, lua.IntValue(int64(i+1)), lua.StringValue(category))
	}

	r.SetEnv(table, "categories", lua.TableValue(categories))

	return lua.TableValue(table)
}

func setString(r *lua.Runtime, table *lua.Table, key, value string) {
	r.RequireBytes(len(value))
	r.SetEnv(table, key, lua.StringValue(value))
}

func goValue(r *lua.Runtime, value lua.Value, depth int) any {
	if depth > 2 {
		return struct{}{}
	}

	switch v := value.Interface().(type) {
	case string, int64, float64, bool:
		return v
	case *lua.Table:
		return goTable(r, v, depth)
	default:
		return struct{}{}
	}
}

func goTable(r *lua.Runtime, table *lua.Table, depth int) any {
	count, sequence := tableShape(r, table)
	if sequence {
		r.RequireArrSize(unsafe.Sizeof(any(nil)), count)
		values := make([]any, count)
		for i := range values {
			r.RequireCPU(1)
			values[i] = goValue(r, table.Get(lua.IntValue(int64(i+1))), depth+1)
		}

		return values
	}

	r.RequireArrSize(unsafe.Sizeof([1]struct {
		key   string
		value any
	}{}), count)
	fields := make(map[string]any, count)
	for key, val, _ := table.Next(lua.NilValue); !key.IsNil(); key, val, _ = table.Next(key) {
		r.RequireCPU(1)
		name, ok := key.TryString()
		if !ok {
			text, _ := key.ToString()
			name = fmt.Sprintf("[%s]", text)
		}

		fields[name] = goValue(r, val, depth+1)
	}

	return fields
}

func tableShape(r *lua.Runtime, table *lua.Table) (count int, sequence bool) {
	positiveInts := true
	var highest int64
	for key, _, _ := table.Next(lua.NilValue); !key.IsNil(); key, _, _ = table.Next(key) {
		r.RequireCPU(1)
		count++
		i, ok := key.TryInt()
		if !ok || i < 1 {
			positiveInts = false
		}

		highest = max(highest, i)
	}

	return count, positiveInts && highest == int64(count)
}
