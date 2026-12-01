package feed

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/eternasuno/moon-feed/internal/source"
)

// DedupKey returns the upstream identity of an entry.
func DedupKey(e source.Entry) string {
	if e.Item.Link != "" {
		return "link:" + e.Item.Link
	}

	if e.GUID != "" {
		return "id:" + e.GUID
	}

	content := e.Item.Content
	if content == "" {
		content = e.Item.Description
	}

	fingerprint := sha256.Sum256([]byte(e.Item.Title + "\x00" + e.PublishedRaw + "\x00" + content))

	return "fp:" + hex.EncodeToString(fingerprint[:])
}

// Track returns the first n distinct entries in upstream list order.
func Track(entries []source.Entry, n int) []Tracked {
	limit := min(n, len(entries))
	if limit <= 0 {
		return nil
	}

	tracked := make([]Tracked, 0, limit)
	seen := make(map[string]struct{}, limit)
	for _, entry := range entries {
		key := DedupKey(entry)
		if _, exists := seen[key]; exists {
			continue
		}

		seen[key] = struct{}{}
		tracked = append(tracked, Tracked{Key: key, Entry: entry})
		if len(tracked) == limit {
			break
		}
	}

	return tracked
}
