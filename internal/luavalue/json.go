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
	"strings"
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
	case nil, bool, int64, string:
		return appendScalar(buf, value)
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
		buf, err = appendScalar(buf, key)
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

func appendScalar(buf []byte, value any) ([]byte, error) {
	if text, ok := value.(string); ok && !utf8.ValidString(text) {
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
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("trailing data after JSON value")
	}

	return decodeNumbers(value, 0)
}

func decodeNumbers(v any, depth int) (any, error) {
	switch value := v.(type) {
	case json.Number:
		if strings.ContainsAny(value.String(), ".eE") {
			return value.Float64()
		}

		if integer, err := value.Int64(); err == nil {
			return integer, nil
		}

		return value.Float64()
	case []any:
		return decodeArrayNumbers(value, depth)
	case map[string]any:
		return decodeObjectNumbers(value, depth)
	default:
		return v, nil
	}
}

func decodeArrayNumbers(values []any, depth int) ([]any, error) {
	if depth == maxDepth {
		return nil, fmt.Errorf("nesting depth exceeds 64")
	}

	kept := values[:0]
	for _, item := range values {
		if item == nil {
			continue
		}

		decoded, err := decodeNumbers(item, depth+1)
		if err != nil {
			return nil, err
		}

		kept = append(kept, decoded)
	}

	clear(values[len(kept):])

	return kept, nil
}

func decodeObjectNumbers(values map[string]any, depth int) (map[string]any, error) {
	if depth == maxDepth {
		return nil, fmt.Errorf("nesting depth exceeds 64")
	}

	for key, item := range values {
		decoded, err := decodeNumbers(item, depth+1)
		if err != nil {
			return nil, err
		}

		values[key] = decoded
	}

	return values, nil
}
