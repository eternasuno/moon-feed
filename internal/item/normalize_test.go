package item_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/item"
)

func TestPubDate(t *testing.T) {
	now := time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC)
	minDate := time.Date(1990, time.January, 1, 0, 0, 0, 0, time.UTC)
	maxDate := now.Add(48 * time.Hour)
	tests := []struct {
		name string
		date *time.Time
		want string
	}{
		{"nil", nil, ""},
		{"before lower bound", new(minDate.Add(-time.Second)), ""},
		{"at lower bound", &minDate, ""},
		{"after lower bound", new(minDate.Add(time.Second)), "1990-01-01T00:00:01Z"},
		{"at upper bound", &maxDate, "2026-12-03T08:00:00Z"},
		{"after upper bound", new(maxDate.Add(time.Nanosecond)), ""},
		{"UTC conversion", new(now.In(time.FixedZone("UTC+8", 8*60*60))), "2026-12-01T08:00:00Z"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := item.PubDate(tc.date, now); got != tc.want {
				t.Fatalf("PubDate() = %q; want %q", got, tc.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	description := strings.Repeat("a", (64<<10)-1)
	content := strings.Repeat("b", (2<<20)-2)
	categories := make([]string, 51)
	categories[0] = "\xff" + strings.Repeat("界", 101)
	categories[50] = "removed"
	input := item.Item{
		Title: strings.Repeat("界", 999) + "\xffé後", Description: description + "界",
		Content: content + "界", Author: strings.Repeat("é", 201),
		Link: "https://example.com/\xffa", PubDate: "2026-12-01T08:00:00Z\xff", Categories: categories,
	}
	want := item.Item{
		Title: strings.Repeat("界", 999) + "é", Description: description, Content: content,
		Author: strings.Repeat("é", 200), Link: "https://example.com/a", PubDate: "2026-12-01T08:00:00Z",
		Categories: make([]string, 50),
	}
	want.Categories[0] = strings.Repeat("界", 100)

	got := item.Truncate(input)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Truncate() lengths title=%d description=%d content=%d author=%d categories=%d; want rune-safe truncation and invalid bytes removed",
			len(got.Title), len(got.Description), len(got.Content), len(got.Author), len(got.Categories))
	}

	if !strings.HasPrefix(input.Categories[0], "\xff") {
		t.Fatal("Truncate changed the input categories")
	}

	if got := item.Truncate(item.Item{}); got.Categories == nil || len(got.Categories) != 0 {
		t.Fatalf("Truncate() categories = %#v; want non-nil empty slice", got.Categories)
	}
}
