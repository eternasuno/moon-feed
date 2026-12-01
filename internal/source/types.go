// Package source reads a feed's source into an ordered entry list.
package source

import "github.com/eternasuno/moon-feed/internal/item"

// KindRSSURL is the only source kind in the core phase: value is the
// upstream feed URL.
const KindRSSURL = "rss_url"

// Source says where a feed's items come from.
type Source struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Channel is the output RSS channel info, maintained by the user.
type Channel struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Link        string `json:"link"`
	Language    string `json:"language"`
	Image       string `json:"image"`
}

// Entry is one upstream item with the extra data needed for its dedup key.
type Entry struct {
	Item         item.Item
	GUID         string
	PublishedRaw string
}

// Result is a successful source read, entries in upstream list order.
type Result struct {
	Channel Channel
	Entries []Entry
}
