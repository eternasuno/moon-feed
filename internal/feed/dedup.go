package feed

import "github.com/eternasuno/moon-feed/internal/source"

// DedupKey returns the upstream identity of an entry.
func DedupKey(e source.Entry) string {
	return e.DedupKey()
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
