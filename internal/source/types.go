// Package source reads a feed's source into an ordered entry list.
package source

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/eternasuno/moon-feed/internal/item"
)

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

// Entry pairs a truncated upstream item with its full-content fingerprint.
type Entry struct {
	Item item.Item
	Key  string
}

// NewEntry computes the dedup key before truncating the upstream item.
func NewEntry(full item.Item) Entry {
	body := full.Content
	if body == "" {
		body = full.Description
	}

	fingerprint := sha256.Sum256([]byte(full.Link + "\x00" + full.Title + "\x00" + body))

	return Entry{Item: item.Truncate(full), Key: hex.EncodeToString(fingerprint[:])}
}

// Result is a successful source read, entries in upstream list order.
type Result struct {
	Channel Channel
	Entries []Entry
}
