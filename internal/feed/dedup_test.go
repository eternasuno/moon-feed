package feed

import (
	"reflect"
	"testing"

	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/source"
)

func TestTrack(t *testing.T) {
	a := source.NewEntry(item.Item{Title: "A"})
	b := source.NewEntry(item.Item{Title: "B", PubDate: "2026-11-29T08:00:00Z"})
	c := source.NewEntry(item.Item{Title: "C"})
	duplicate := source.NewEntry(item.Item{Title: "B", PubDate: "2026-11-30T08:00:00Z"})
	entries := []source.Entry{a, b, duplicate, c, source.NewEntry(item.Item{Title: "D"})}
	want := []Tracked{{Key: a.Key, Entry: a}, {Key: b.Key, Entry: b}, {Key: c.Key, Entry: c}}
	if got := Track(entries, 3); !reflect.DeepEqual(got, want) {
		t.Fatalf("Track = %+v, want %+v", got, want)
	}

	if got := Track(entries, 0); len(got) != 0 {
		t.Fatalf("Track with zero retention = %+v", got)
	}
}
