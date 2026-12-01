// Package source reads a feed's source into an ordered entry list.
package source

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"strings"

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

// Entry is one upstream item with the extra data needed for its dedup key.
type Entry struct {
	Item         item.Item
	GUID         string
	PublishedRaw string
	dedupKey     string
}

// DedupKey returns the upstream identity, using the entry fields for synthetic entries.
func (e Entry) DedupKey() string {
	switch {
	case e.dedupKey != "":
		return e.dedupKey
	case e.Item.Link != "":
		return "link:" + e.Item.Link
	case e.GUID != "":
		return "id:" + e.GUID
	}

	content := cmp.Or(e.Item.Content, e.Item.Description)
	fingerprint := sha256.Sum256([]byte(e.Item.Title + "\x00" + e.PublishedRaw + "\x00" + content))

	return "fp:" + hex.EncodeToString(fingerprint[:])
}

func (e Entry) withTruncatedItem() Entry {
	full := e
	e.Item = item.Truncate(e.Item)

	if full.Item.Link != e.Item.Link {
		full.Item.Link = strings.ToValidUTF8(full.Item.Link, "")
	}

	if full.Item.Link != "" || e.GUID != "" {
		if full.Item.Link != e.Item.Link {
			e.dedupKey = full.DedupKey()
		}

		return e
	}

	full.Item.Title = strings.ToValidUTF8(full.Item.Title, "")
	full.Item.Content = strings.ToValidUTF8(full.Item.Content, "")
	full.Item.Description = strings.ToValidUTF8(full.Item.Description, "")
	fullBody := cmp.Or(full.Item.Content, full.Item.Description)
	body := cmp.Or(e.Item.Content, e.Item.Description)
	if full.Item.Title != e.Item.Title || fullBody != body {
		e.dedupKey = full.DedupKey()
	}

	return e
}

// Result is a successful source read, entries in upstream list order.
type Result struct {
	Channel Channel
	Entries []Entry
}
