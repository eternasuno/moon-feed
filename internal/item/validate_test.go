package item_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/item"
)

func TestValidateReturnExamples(t *testing.T) {
	unchanged := map[string]any{
		"title": "A", "link": "https://example.com/a", "description": "<p>A</p>",
		"content": "<p>Body</p>", "author": "Writer", "categories": []any{"News"},
		"pubDate": "2026-12-01T08:00:00Z",
	}
	tests := []struct {
		name  string
		input any
		want  item.Item
		err   string
	}{
		{"unchanged", unchanged, item.Item{
			Title: "A", Link: "https://example.com/a", Description: "<p>A</p>",
			Content: "<p>Body</p>", Author: "Writer", Categories: []string{"News"},
			PubDate: "2026-12-01T08:00:00Z",
		}, ""},
		{"title only", map[string]any{"title": "A"}, item.Item{Title: "A", Categories: []string{}}, ""},
		{"valid date", map[string]any{"title": "A", "pubDate": "2026-12-01T08:00:00Z"}, item.Item{
			Title: "A", PubDate: "2026-12-01T08:00:00Z", Categories: []string{},
		}, ""},
		{"string", "skip", item.Item{}, "must return an item or nil"},
		{"unknown field", map[string]any{"title": "A", "foo": int64(1)}, item.Item{}, "unknown field: foo"},
		{"wrong type", map[string]any{"title": int64(1)}, item.Item{}, "wrong field type: title"},
		{"invalid date", map[string]any{"title": "A", "pubDate": "yesterday"}, item.Item{}, "invalid pubDate"},
		{"link only", map[string]any{"link": "https://example.com/a"}, item.Item{}, "title and description both empty"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := item.Validate(tc.input)
			if tc.err != "" {
				assertErrorPrefix(t, err, tc.err)
				return
			}

			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Validate() = %#v, %v; want %#v, nil", got, err, tc.want)
			}
		})
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name  string
		input any
		want  string
	}{
		{"empty sequence", []any{}, "title and description both empty"},
		{"empty map", map[string]any{}, "title and description both empty"},
		{"sequence", []any{"A"}, "must return an item or nil"},
		{"categories map", map[string]any{"categories": map[string]any{"a": "A"}}, "wrong field type: categories"},
		{"categories scalar", map[string]any{"categories": true}, "wrong field type: categories"},
		{"category member type", map[string]any{"categories": []any{"\xff", true}}, "wrong field type: categories"},
		{"category UTF-8 before length", map[string]any{"categories": []any{strings.Repeat("a", 101), "\xff"}}, "invalid UTF-8: categories"},
		{"title UTF-8 before length", map[string]any{"title": strings.Repeat("a", 1000) + "\xff"}, "invalid UTF-8: title"},
		{"date UTF-8 before parsing", map[string]any{"pubDate": "\xff"}, "invalid UTF-8: pubDate"},
		{"link UTF-8 before parsing", map[string]any{"link": "\xff"}, "invalid UTF-8: link"},
		{"sorted fields", map[string]any{"title": true, "pubDate": "yesterday", "author": true, "xyz": true}, "wrong field type: author"},
		{"sorted unknown fields", map[string]any{"zzz": true, "aaa": true}, "unknown field: aaa"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := item.Validate(tc.input)
			assertErrorPrefix(t, err, tc.want)
		})
	}

	_, err := item.Validate([]any{true})
	if !errors.Is(err, item.ErrNotItem) {
		t.Fatalf("Validate(sequence) error = %v; want ErrNotItem", err)
	}
}

func TestValidateEmptyCategories(t *testing.T) {
	for _, categories := range []any{[]any{}, map[string]any{}} {
		got, err := item.Validate(map[string]any{"description": "A", "categories": categories})
		if err != nil || got.Categories == nil || len(got.Categories) != 0 {
			t.Fatalf("Validate(%#v) categories = %#v, %v; want non-nil empty slice", categories, got.Categories, err)
		}
	}
}

func TestValidateLink(t *testing.T) {
	tests := []struct {
		link string
		ok   bool
	}{
		{"", true}, {"http://example.com", true}, {"HTTPS://example.com:8443/a#b", true},
		{"https://[::1]/a", true}, {"https://", false}, {"https://:80", false},
		{"https:example.com", false}, {"//example.com/a", false}, {"/path", false},
		{"ftp://example.com/a", false}, {"https://example.com/%zz", false},
	}

	for _, tc := range tests {
		t.Run(tc.link, func(t *testing.T) {
			got, err := item.Validate(map[string]any{"title": "A", "link": tc.link})
			if !tc.ok {
				assertErrorPrefix(t, err, "invalid link")
				return
			}

			if err != nil || got.Link != tc.link {
				t.Fatalf("Validate() link = %q, %v; want %q, nil", got.Link, err, tc.link)
			}
		})
	}
}

func TestValidateLimits(t *testing.T) {
	categories := make([]any, 50)
	for i := range categories {
		categories[i] = "category"
	}

	tests := []struct {
		name string
		key  string
		at   any
		over any
	}{
		{"title runes", "title", strings.Repeat("界", 1000), strings.Repeat("界", 1001)},
		{"description bytes", "description", strings.Repeat("é", 32<<10), strings.Repeat("é", 32<<10) + "a"},
		{"content bytes", "content", strings.Repeat("é", 1<<20), strings.Repeat("é", 1<<20) + "a"},
		{"author runes", "author", strings.Repeat("界", 200), strings.Repeat("界", 201)},
		{"category count", "categories", categories, append(categories, "extra")},
		{"category runes", "categories", []any{strings.Repeat("界", 100)}, []any{strings.Repeat("界", 101)}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fields := map[string]any{"title": "A"}
			fields[tc.key] = tc.at
			if _, err := item.Validate(fields); err != nil {
				t.Fatalf("Validate() at limit: %v", err)
			}

			fields[tc.key] = tc.over
			_, err := item.Validate(fields)
			assertErrorPrefix(t, err, "field too long: "+tc.key)
		})
	}
}

func assertErrorPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("error = %v; want prefix %q", err, prefix)
	}
}
