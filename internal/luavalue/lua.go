package luavalue

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"

	rt "github.com/arnodel/golua/runtime"
)

const maxDepth = 64

// ErrTooLarge reports that a Lua value exceeds its JSON size budget.
var ErrTooLarge = errors.New("value too large")

type conversion struct {
	active    map[*rt.Table]bool
	remaining int
	limited   bool
}

// ToGo converts a Lua value to the Go representation. A zero budget is unlimited.
func ToGo(v rt.Value, budget int) (any, error) {
	state := conversion{
		active:    make(map[*rt.Table]bool),
		remaining: budget,
		limited:   budget != 0,
	}

	converted, err := state.value(v, "", 0)
	if err != nil {
		return nil, err
	}

	return converted, nil
}

func (c *conversion) value(v rt.Value, path string, depth int) (any, error) {
	switch v.Type() {
	case rt.NilType:
		return nil, c.spend(4)
	case rt.BoolType:
		value := v.AsBool()
		if value {
			return true, c.spend(4)
		}

		return false, c.spend(5)
	case rt.IntType:
		value := v.AsInt()
		var buf [24]byte
		return value, c.spend(len(strconv.AppendInt(buf[:0], value, 10)))
	case rt.FloatType:
		value := v.AsFloat()
		if !finite(value) {
			return nil, pathError(path, "non-finite float")
		}

		var buf [32]byte
		return value, c.spend(len(appendFloat(buf[:0], value)))
	case rt.StringType:
		value := v.AsString()
		return value, c.string(value, path, "invalid UTF-8 string")
	case rt.TableType:
		return c.table(v.AsTable(), path, depth)
	default:
		return nil, pathError(path, "unsupported "+v.TypeName())
	}
}

func (c *conversion) table(table *rt.Table, path string, depth int) (any, error) {
	if depth == maxDepth {
		return nil, pathError(path, "nesting depth exceeds 64")
	}

	if c.active[table] {
		return nil, pathError(path, "cycle")
	}

	if err := c.spend(2); err != nil {
		return nil, err
	}

	c.active[table] = true
	defer delete(c.active, table)

	key, value, _ := table.Next(rt.NilValue)
	if key.IsNil() {
		return []any{}, nil
	}

	if key.Type() == rt.StringType {
		return c.object(table, key, value, path, depth+1)
	}

	return c.array(table, key, value, path, depth+1)
}

func (c *conversion) object(table *rt.Table, key, value rt.Value, path string, depth int) (any, error) {
	result := make(map[string]any)
	for ; !key.IsNil(); key, value, _ = table.Next(key) {
		if err := checkKey(key, rt.StringType, path); err != nil {
			return nil, err
		}

		name := key.AsString()
		if err := c.string(name, path, "invalid UTF-8 map key"); err != nil {
			return nil, err
		}

		if err := c.spendEntry(len(result), 1); err != nil {
			return nil, err
		}

		converted, err := c.value(value, path+"."+name, depth)
		if err != nil {
			return nil, err
		}

		result[name] = converted
	}

	return result, nil
}

func (c *conversion) array(table *rt.Table, key, value rt.Value, path string, depth int) (any, error) {
	entries := make(map[int64]any)
	var last int64
	for ; !key.IsNil(); key, value, _ = table.Next(key) {
		if err := checkKey(key, rt.IntType, path); err != nil {
			return nil, err
		}

		index := key.AsInt()
		itemPath := indexPath(path, index)
		if index <= 0 {
			return nil, pathError(itemPath, "sparse array")
		}

		if err := c.spendEntry(len(entries), 0); err != nil {
			return nil, err
		}

		converted, err := c.value(value, itemPath, depth)
		if err != nil {
			return nil, err
		}

		entries[index] = converted
		last = max(last, index)
	}

	return orderArray(entries, last, path)
}

func orderArray(entries map[int64]any, last int64, path string) ([]any, error) {
	if last > int64(len(entries)) {
		for index := int64(1); ; index++ {
			if _, exists := entries[index]; !exists {
				return nil, pathError(indexPath(path, index), "sparse array")
			}
		}
	}

	result := make([]any, len(entries))
	for index, value := range entries {
		result[index-1] = value
	}

	return result, nil
}

func checkKey(key rt.Value, expected rt.ValueType, path string) error {
	switch key.Type() {
	case expected:
		return nil
	case rt.IntType, rt.StringType:
		return pathError(path, "mixed keys")
	default:
		return pathError(path, "invalid table key")
	}
}

func indexPath(path string, index int64) string {
	return path + "[" + strconv.FormatInt(index, 10) + "]"
}

func pathError(path, reason string) error {
	if path == "" {
		path = "$"
	}

	return fmt.Errorf("%s: %s", path, reason)
}

func (c *conversion) spend(size int) error {
	if c.limited {
		if size > c.remaining {
			return ErrTooLarge
		}

		c.remaining -= size
	}

	return nil
}

// spendEntry accounts for the comma and, for object entries, the colon.
func (c *conversion) spendEntry(previousEntries, colonBytes int) error {
	if previousEntries > 0 {
		colonBytes++
	}

	return c.spend(colonBytes)
}

func (c *conversion) string(value, path, invalidReason string) error {
	if err := c.spend(len(value)); err != nil {
		return err
	}

	if err := c.spend(2); err != nil {
		return err
	}

	for len(value) > 0 {
		char, width := utf8.DecodeRuneInString(value)
		if char == utf8.RuneError && width == 1 {
			return pathError(path, invalidReason)
		}

		if err := c.spend(escapeOverhead(char)); err != nil {
			return err
		}

		value = value[width:]
	}

	return nil
}

// escapeOverhead adds the extra bytes used by encoding/json's string escapes.
func escapeOverhead(char rune) int {
	switch char {
	case '"', '\\', '\b', '\f', '\n', '\r', '\t':
		return 1
	case '<', '>', '&':
		return 5
	case '\u2028', '\u2029':
		return 3
	default:
		if char < ' ' {
			return 5
		}

		return 0
	}
}

// ToLua builds a Lua value from the Go representation produced by ToGo or Decode.
func ToLua(v any) rt.Value {
	switch value := v.(type) {
	case nil:
		return rt.NilValue
	case bool:
		return rt.BoolValue(value)
	case int64:
		return rt.IntValue(value)
	case float64:
		return rt.FloatValue(value)
	case string:
		return rt.StringValue(value)
	case []any:
		table := rt.NewTableWithCapacity(len(value), 0)
		for index, item := range value {
			table.Set(rt.IntValue(int64(index)+1), ToLua(item))
		}

		return rt.TableValue(table)
	case map[string]any:
		table := rt.NewTableWithCapacity(0, len(value))
		for key, item := range value {
			table.Set(rt.StringValue(key), ToLua(item))
		}

		return rt.TableValue(table)
	default:
		panic(fmt.Sprintf("unsupported Go value %T", v))
	}
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
