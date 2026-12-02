// Package rss validates script results and renders them as RSS 2.0.
package rss

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Channel is the complete feed returned by a script, in publication order.
type Channel struct {
	Title, Link, Description string
	Items                    []Item
}

// Item is a script's feed entry. PubDate is in Unix milliseconds.
type Item struct {
	GUID, Title, Link, Description string
	PubDate                        int64
}

// Validate converts a script's return value into a channel or reports the invalid field.
func Validate(v any) (Channel, error) {
	fields, ok := v.(map[string]any)
	if !ok {
		return Channel{}, fmt.Errorf("return value: expected table")
	}

	if err := rejectUnknown(fields, "", "title", "link", "description", "items"); err != nil {
		return Channel{}, err
	}

	text, err := readTextFields(fields, "")
	if err != nil {
		return Channel{}, err
	}

	items, err := required[[]any](fields, "items", "", "array")
	if err != nil {
		return Channel{}, err
	}

	entries, err := validateItems(items)
	if err != nil {
		return Channel{}, err
	}

	return Channel{Title: text.title, Link: text.link, Description: text.description, Items: entries}, nil
}

func validateItems(values []any) ([]Item, error) {
	items := make([]Item, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for i, value := range values {
		path := fmt.Sprintf("items[%d]", i+1)
		item, err := validateItem(value, path)
		if err != nil {
			return nil, err
		}

		if _, ok := seen[item.GUID]; ok {
			return nil, fmt.Errorf("%s.guid: duplicate", path)
		}

		seen[item.GUID] = struct{}{}
		items = append(items, item)
	}

	return items, nil
}

func validateItem(v any, path string) (Item, error) {
	fields, ok := v.(map[string]any)
	if !ok {
		return Item{}, fmt.Errorf("%s: expected table", path)
	}

	prefix := path + "."
	if err := rejectUnknown(fields, prefix, "guid", "title", "link", "description", "pubDate"); err != nil {
		return Item{}, err
	}

	guid, err := readString(fields, "guid", prefix)
	if err != nil {
		return Item{}, err
	}

	if guid == "" {
		return Item{}, fmt.Errorf("%sguid: must not be empty", prefix)
	}

	if strings.ContainsFunc(guid, forbiddenXML) {
		return Item{}, fmt.Errorf("%sguid: contains XML-forbidden characters", prefix)
	}

	text, err := readTextFields(fields, prefix)
	if err != nil {
		return Item{}, err
	}

	pubDate, err := required[int64](fields, "pubDate", prefix, "integer milliseconds")
	if err != nil {
		return Item{}, err
	}

	if year := time.UnixMilli(pubDate).UTC().Year(); year < 1 || year > 9999 {
		return Item{}, fmt.Errorf("%spubDate: UTC year must be in 1..9999", prefix)
	}

	return Item{GUID: guid, Title: text.title, Link: text.link, Description: text.description, PubDate: pubDate}, nil
}

type textFields struct {
	title, link, description string
}

func readTextFields(fields map[string]any, prefix string) (textFields, error) {
	title, err := readString(fields, "title", prefix)
	if err != nil {
		return textFields{}, err
	}

	link, err := readString(fields, "link", prefix)
	if err != nil {
		return textFields{}, err
	}

	description, err := readString(fields, "description", prefix)
	if err != nil {
		return textFields{}, err
	}

	return textFields{title: title, link: link, description: description}, nil
}

func readString(fields map[string]any, key, prefix string) (string, error) {
	value, err := required[string](fields, key, prefix, "string")
	if err != nil {
		return "", err
	}

	if !utf8.ValidString(value) {
		return "", fmt.Errorf("%s%s: expected valid UTF-8", prefix, key)
	}

	return value, nil
}

func required[T any](fields map[string]any, key, prefix, expected string) (T, error) {
	value, exists := fields[key]
	var zero T
	if !exists {
		return zero, fmt.Errorf("%s%s: missing", prefix, key)
	}

	typed, ok := value.(T)
	if !ok {
		return zero, fmt.Errorf("%s%s: expected %s", prefix, key, expected)
	}

	return typed, nil
}

func rejectUnknown(fields map[string]any, prefix string, keys ...string) error {
	for key := range fields {
		if !slices.Contains(keys, key) {
			return fmt.Errorf("%s%s: unknown field", prefix, key)
		}
	}

	return nil
}

func forbiddenXML(r rune) bool {
	switch {
	case r == '\t', r == '\n', r == '\r':
		return false
	case r >= 0x20 && r <= 0xD7FF, r >= 0xE000 && r <= 0xFFFD, r >= 0x10000 && r <= utf8.MaxRune:
		return false
	default:
		return true
	}
}
