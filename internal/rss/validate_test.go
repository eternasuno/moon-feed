package rss_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/rss"
)

func TestValidateInvalidReturn(t *testing.T) {
	cases := []struct {
		name string
		edit func(map[string]any, map[string]any) any
		want string
	}{
		{"non-table", func(_, _ map[string]any) any { return true }, "return value: expected table"},
		{"missing title", func(ch, _ map[string]any) any { delete(ch, "title"); return ch }, "title: missing"},
		{"missing guid", func(ch, item map[string]any) any { delete(item, "guid"); return ch }, "items[1].guid: missing"},
		{"string pubDate", changeItem("pubDate", "0"), "items[1].pubDate: expected integer milliseconds"},
		{"float pubDate", changeItem("pubDate", float64(0)), "items[1].pubDate: expected integer milliseconds"},
		{"missing pubDate", func(ch, item map[string]any) any { delete(item, "pubDate"); return ch }, "items[1].pubDate: missing"},
		{"duplicate guid", func(ch, item map[string]any) any { ch["items"] = []any{item, item}; return ch }, "items[2].guid: duplicate"},
		{"forbidden guid", changeItem("guid", "bad\x01id"), "items[1].guid: contains XML-forbidden characters"},
		{"empty guid", changeItem("guid", ""), "items[1].guid: must not be empty"},
		{"invalid UTF-8", changeItem("title", "\xff"), "items[1].title: expected valid UTF-8"},
		{"unknown channel key", func(ch, _ map[string]any) any { ch["extra"] = true; return ch }, "extra: unknown field"},
		{"unknown item key", changeItem("extra", true), "items[1].extra: unknown field"},
		{"wrong string type", changeItem("link", true), "items[1].link: expected string"},
		{"year zero", changeItem("pubDate", time.Date(0, 12, 31, 23, 59, 59, 999000000, time.UTC).UnixMilli()), "items[1].pubDate: UTC year must be in 1..9999"},
		{"year 10000", changeItem("pubDate", time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()), "items[1].pubDate: UTC year must be in 1..9999"},
		{"items is a map", func(ch, item map[string]any) any { ch["items"] = map[string]any{"2": item}; return ch }, "items: expected array"},
		{"non-table item", func(ch, _ map[string]any) any { ch["items"] = []any{true}; return ch }, "items[1]: expected table"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			channel, item := returnValue()
			_, err := rss.Validate(tc.edit(channel, item))
			if err == nil || err.Error() != tc.want {
				t.Fatalf("Validate error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestValidateCompleteFeed(t *testing.T) {
	channel, item := returnValue()
	item["pubDate"] = int64(-1)
	second := map[string]any{"guid": "two", "title": "second", "link": "", "description": "", "pubDate": int64(0)}
	channel["items"] = []any{item, second}
	want := rss.Channel{
		Title: "Feed", Link: "https://example.com", Description: "Channel description",
		Items: []rss.Item{
			{GUID: "one", Title: "first", Link: "https://example.com/1", Description: "Item description", PubDate: -1},
			{GUID: "two", Title: "second"},
		},
	}
	got, err := rss.Validate(channel)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Validate = (%+v, %v), want %+v", got, err, want)
	}
}

func TestValidateEmptyFeed(t *testing.T) {
	channel, _ := returnValue()
	channel["items"] = []any{}
	got, err := rss.Validate(channel)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("Validate = (%+v, %v), want an empty feed", got, err)
	}
}

func returnValue() (map[string]any, map[string]any) {
	item := map[string]any{
		"guid": "one", "title": "first", "link": "https://example.com/1",
		"description": "Item description", "pubDate": int64(0),
	}
	channel := map[string]any{
		"title": "Feed", "link": "https://example.com", "description": "Channel description",
		"items": []any{item},
	}

	return channel, item
}

func changeItem(key string, value any) func(map[string]any, map[string]any) any {
	return func(channel, item map[string]any) any {
		item[key] = value

		return channel
	}
}
