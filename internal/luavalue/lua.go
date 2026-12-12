package luavalue

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	rt "github.com/arnodel/golua/runtime"
)

const maxDepth = 64

// ErrTooLarge reports that a Lua value exceeds its JSON size budget.
var ErrTooLarge = errors.New("value too large")

type conversion struct {
	active    map[*rt.Table]bool
	remaining int
}

// ToGo converts a Lua value to the Go representation within the given byte budget.
func ToGo(v rt.Value, budget int) (any, error) {
	state := conversion{
		active:    make(map[*rt.Table]bool),
		remaining: budget,
	}

	var path [maxDepth]rt.Value
	converted, err := state.value(v, path[:0])
	if err != nil {
		return nil, err
	}

	return converted, nil
}

func (c *conversion) value(v rt.Value, path []rt.Value) (any, error) {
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
		return c.table(v.AsTable(), path)
	default:
		return nil, pathError(path, "unsupported "+v.TypeName())
	}
}

func (c *conversion) table(table *rt.Table, path []rt.Value) (any, error) {
	if len(path) == maxDepth {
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
		return c.object(table, key, value, path)
	}

	return c.array(table, key, value, path)
}

func (c *conversion) object(table *rt.Table, key, value rt.Value, path []rt.Value) (any, error) {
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

		converted, err := c.value(value, append(path, key))
		if err != nil {
			return nil, err
		}

		result[name] = converted
	}

	return result, nil
}

func (c *conversion) array(table *rt.Table, key, value rt.Value, path []rt.Value) (any, error) {
	var result []any
	var entries map[int64]any
	for ; !key.IsNil(); key, value, _ = table.Next(key) {
		if err := checkKey(key, rt.IntType, path); err != nil {
			return nil, err
		}

		converted, err := c.arrayItem(key, value, path, len(result)+len(entries))
		if err != nil {
			return nil, err
		}

		index := key.AsInt()
		if entries == nil && index == int64(len(result))+1 {
			result = append(result, converted)
			continue
		}

		if entries == nil {
			entries = make(map[int64]any)
		}

		entries[index] = converted
	}

	return orderArray(result, entries, path)
}

func (c *conversion) arrayItem(key, value rt.Value, path []rt.Value, previousEntries int) (any, error) {
	path = append(path, key)
	if key.AsInt() <= 0 {
		return nil, pathError(path, "sparse array")
	}

	if err := c.spendEntry(previousEntries, 0); err != nil {
		return nil, err
	}

	return c.value(value, path)
}

func orderArray(result []any, entries map[int64]any, path []rt.Value) ([]any, error) {
	for range len(entries) {
		index := int64(len(result)) + 1
		value, exists := entries[index]
		if !exists {
			return nil, pathError(append(path, rt.IntValue(index)), "sparse array")
		}

		result = append(result, value)
	}

	return result, nil
}

func checkKey(key rt.Value, expected rt.ValueType, path []rt.Value) error {
	switch key.Type() {
	case expected:
		return nil
	case rt.IntType, rt.StringType:
		return pathError(path, "mixed keys")
	default:
		return pathError(path, "invalid table key")
	}
}

func pathError(path []rt.Value, reason string) error {
	var text strings.Builder
	if len(path) == 0 {
		text.WriteByte('$')
	}

	for _, key := range path {
		if key.Type() == rt.StringType {
			text.WriteByte('.')
			text.WriteString(key.AsString())
			continue
		}

		text.WriteByte('[')
		text.WriteString(strconv.FormatInt(key.AsInt(), 10))
		text.WriteByte(']')
	}

	return fmt.Errorf("%s: %s", text.String(), reason)
}

func (c *conversion) spend(size int) error {
	if size > c.remaining {
		return ErrTooLarge
	}

	c.remaining -= size

	return nil
}

// spendEntry accounts for the comma and, for object entries, the colon.
func (c *conversion) spendEntry(previousEntries, colonBytes int) error {
	if previousEntries > 0 {
		colonBytes++
	}

	return c.spend(colonBytes)
}

func (c *conversion) string(value string, path []rt.Value, invalidReason string) error {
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
