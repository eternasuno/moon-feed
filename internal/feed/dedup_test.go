package feed

import (
	"slices"
	"testing"

	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/source"
)

func TestDedupKey(t *testing.T) {
	entry := source.Entry{
		Item: item.Item{
			Link: "https://Example.com/a%2Fb", Title: "title", Content: "body",
			Description: "summary", PubDate: "2026-12-01T00:00:00Z",
		},
		GUID: "guid", PublishedRaw: "raw",
	}

	if got := DedupKey(entry); got != "link:https://Example.com/a%2Fb" {
		t.Fatalf("link key = %q", got)
	}

	entry.Item.Link = ""
	if got := DedupKey(entry); got != "id:guid" {
		t.Fatalf("GUID key = %q", got)
	}

	entry.GUID = ""
	const fingerprint = "fp:5590f23cc7f71d572abeb567a0ba94dbd53e40ce116f61ce71e6a8c5945b410b"
	if got := DedupKey(entry); got != fingerprint {
		t.Fatalf("content fingerprint = %q, want %q", got, fingerprint)
	}

	entry.Item.PubDate = ""
	if got := DedupKey(entry); got != fingerprint {
		t.Fatalf("fingerprint after parsed date changed = %q, want %q", got, fingerprint)
	}

	entry.Item.Content = ""
	const fallback = "fp:9b7c8ef8cb662abafeeeaa448c8fac730ffe66e6c0cfe98352281bfcdf120612"
	if got := DedupKey(entry); got != fallback {
		t.Fatalf("description fingerprint = %q, want %q", got, fallback)
	}
}

func TestTrack(t *testing.T) {
	a := source.Entry{GUID: "A", PublishedRaw: "1"}
	b := source.Entry{GUID: "B", PublishedRaw: "2"}
	c := source.Entry{GUID: "C", PublishedRaw: "4"}
	entries := []source.Entry{a, b, {GUID: "B", PublishedRaw: "3"}, c, {GUID: "D", PublishedRaw: "5"}}
	want := []Tracked{{Key: "id:A", Entry: a}, {Key: "id:B", Entry: b}, {Key: "id:C", Entry: c}}
	got := Track(entries, 3)
	if !slices.EqualFunc(got, want, func(got, want Tracked) bool {
		return got.Key == want.Key && got.Entry.GUID == want.Entry.GUID &&
			got.Entry.PublishedRaw == want.Entry.PublishedRaw
	}) {
		t.Fatalf("Track = %+v, want %+v", got, want)
	}

	if got := Track(entries, 0); len(got) != 0 {
		t.Fatalf("Track with zero retention = %+v", got)
	}
}
