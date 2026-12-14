package luavalue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"unicode/utf8"
)

// Encode writes JSON while preserving the distinction between integers and floats.
func Encode(v any) ([]byte, error) {
	return appendJSON(nil, v, 0)
}

func appendJSON(buf []byte, v any, depth int) ([]byte, error) {
	switch value := v.(type) {
	case float64:
		if !finite(value) {
			return nil, fmt.Errorf("non-finite float")
		}

		return appendFloat(buf, value), nil
	case []any:
		return appendArray(buf, value, depth)
	case map[string]any:
		return appendObject(buf, value, depth)
	case nil:
		return append(buf, "null"...), nil
	case bool:
		return strconv.AppendBool(buf, value), nil
	case int64:
		return strconv.AppendInt(buf, value, 10), nil
	case string:
		return appendString(buf, value)
	default:
		return nil, fmt.Errorf("unsupported Go value %T", v)
	}
}

func appendFloat(buf []byte, value float64) []byte {
	start := len(buf)
	buf = strconv.AppendFloat(buf, value, 'g', -1, 64)
	if !bytes.ContainsAny(buf[start:], ".e") {
		buf = append(buf, '.', '0')
	}

	return buf
}

func appendArray(buf []byte, values []any, depth int) ([]byte, error) {
	if depth == maxDepth {
		return nil, fmt.Errorf("nesting depth exceeds 64")
	}

	buf = append(buf, '[')
	for index, value := range values {
		if index > 0 {
			buf = append(buf, ',')
		}

		var err error
		buf, err = appendJSON(buf, value, depth+1)
		if err != nil {
			return nil, err
		}
	}

	return append(buf, ']'), nil
}

func appendObject(buf []byte, values map[string]any, depth int) ([]byte, error) {
	if depth == maxDepth {
		return nil, fmt.Errorf("nesting depth exceeds 64")
	}

	buf = append(buf, '{')
	for index, key := range slices.Sorted(maps.Keys(values)) {
		if index > 0 {
			buf = append(buf, ',')
		}

		var err error
		buf, err = appendString(buf, key)
		if err != nil {
			return nil, err
		}

		buf, err = appendJSON(append(buf, ':'), values[key], depth+1)
		if err != nil {
			return nil, err
		}
	}

	return append(buf, '}'), nil
}

func appendString(buf []byte, value string) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("invalid UTF-8 string")
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	return append(buf, encoded...), nil
}

// Decode reads one JSON value into the Go representation.
func Decode(data []byte) (any, error) {
	if err := checkJSONDepth(data); err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("trailing data after JSON value")
	}

	return decodeNumbers(value)
}

func checkJSONDepth(data []byte) error {
	depth := 0
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '"':
			i += jsonStringEnd(data[i+1:])
		case '[', '{':
			depth++
			if depth > maxDepth {
				return fmt.Errorf("nesting depth exceeds 64")
			}
		case ']', '}':
			depth--
		}
	}

	return nil
}

func jsonStringEnd(data []byte) int {
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}

	return len(data)
}

func decodeNumbers(v any) (any, error) {
	switch value := v.(type) {
	case json.Number:
		if integer, err := value.Int64(); err == nil {
			return integer, nil
		}

		return value.Float64()
	case []any:
		return decodeArrayNumbers(value)
	case map[string]any:
		return decodeObjectNumbers(value)
	default:
		return v, nil
	}
}

func decodeArrayNumbers(values []any) ([]any, error) {
	kept := values[:0]
	for _, item := range values {
		if item == nil {
			continue
		}

		decoded, err := decodeNumbers(item)
		if err != nil {
			return nil, err
		}

		kept = append(kept, decoded)
	}

	clear(values[len(kept):])

	return kept, nil
}

func decodeObjectNumbers(values map[string]any) (map[string]any, error) {
	for key, item := range values {
		decoded, err := decodeNumbers(item)
		if err != nil {
			return nil, err
		}

		values[key] = decoded
	}

	return values, nil
}
