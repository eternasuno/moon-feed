package item

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"time"
	"unicode/utf8"
)

const (
	titleRunes       = 1000
	descriptionBytes = 64 << 10
	contentBytes     = 2 << 20
	authorRunes      = 200
	categoryCount    = 50
	categoryRunes    = 100
)

// ErrNotItem is returned when a script value cannot represent an item table.
var ErrNotItem = errors.New("must return an item or nil")

// Validate converts a sandbox return table into an item in field-name order.
func Validate(v any) (Item, error) {
	fields, ok := v.(map[string]any)
	if !ok {
		sequence, ok := v.([]any)
		if !ok || len(sequence) != 0 {
			return Item{}, ErrNotItem
		}
	}

	it := Item{Categories: []string{}}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if err := setField(&it, name, fields[name]); err != nil {
			return Item{}, err
		}
	}

	if it.Title == "" && it.Description == "" {
		return Item{}, errors.New("title and description both empty")
	}

	return it, nil
}

func setField(it *Item, name string, value any) error {
	if name == "categories" {
		categories, err := validateCategories(value)
		if err != nil {
			return err
		}

		it.Categories = categories
		return nil
	}

	dest := stringField(it, name)
	if dest == nil {
		return fmt.Errorf("unknown field: %s", name)
	}

	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("wrong field type: %s", name)
	}

	if err := validateString(name, text); err != nil {
		return err
	}

	*dest = text

	return nil
}

func stringField(it *Item, name string) *string {
	switch name {
	case "title":
		return &it.Title
	case "link":
		return &it.Link
	case "description":
		return &it.Description
	case "content":
		return &it.Content
	case "author":
		return &it.Author
	case "pubDate":
		return &it.PubDate
	default:
		return nil
	}
}

func validateString(name, text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("invalid UTF-8: %s", name)
	}

	if stringFieldTooLong(name, text) {
		return fmt.Errorf("field too long: %s", name)
	}

	if name == "pubDate" && text != "" {
		if _, err := time.Parse(time.RFC3339, text); err != nil {
			return errors.New("invalid pubDate")
		}
	}

	if name == "link" && text != "" && !validWebURL(text) {
		return errors.New("invalid link")
	}

	return nil
}

func stringFieldTooLong(name, text string) bool {
	switch name {
	case "title":
		return utf8.RuneCountInString(text) > titleRunes
	case "description":
		return len(text) > descriptionBytes
	case "content":
		return len(text) > contentBytes
	case "author":
		return utf8.RuneCountInString(text) > authorRunes
	default:
		return false
	}
}

func validWebURL(text string) bool {
	parsed, err := url.Parse(text)

	return err == nil && parsed.Hostname() != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func validateCategories(value any) ([]string, error) {
	if fields, ok := value.(map[string]any); ok && len(fields) == 0 {
		return []string{}, nil
	}

	sequence, ok := value.([]any)
	if !ok {
		return nil, errors.New("wrong field type: categories")
	}

	categories := make([]string, len(sequence))
	for i, entry := range sequence {
		text, ok := entry.(string)
		if !ok {
			return nil, errors.New("wrong field type: categories")
		}

		categories[i] = text
	}

	return checkCategoryText(categories)
}

func checkCategoryText(categories []string) ([]string, error) {
	for _, text := range categories {
		if !utf8.ValidString(text) {
			return nil, errors.New("invalid UTF-8: categories")
		}
	}

	if len(categories) > categoryCount {
		return nil, errors.New("field too long: categories")
	}

	for _, text := range categories {
		if utf8.RuneCountInString(text) > categoryRunes {
			return nil, errors.New("field too long: categories")
		}
	}

	return categories, nil
}
