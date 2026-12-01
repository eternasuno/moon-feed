package item

import (
	"strings"
	"time"
	"unicode/utf8"
)

var earliestPubDate = time.Date(1990, time.January, 1, 0, 0, 0, 0, time.UTC)

// PubDate formats an upstream publication date within the accepted time window.
func PubDate(t *time.Time, now time.Time) string {
	if t == nil || !t.After(earliestPubDate) || t.After(now.Add(48*time.Hour)) {
		return ""
	}

	return t.UTC().Format(time.RFC3339)
}

// Truncate removes invalid UTF-8 and applies the item size limits to host data.
func Truncate(it Item) Item {
	it.Title = cutRunes(strings.ToValidUTF8(it.Title, ""), titleRunes)
	it.Description = cutBytes(strings.ToValidUTF8(it.Description, ""), descriptionBytes)
	it.Content = cutBytes(strings.ToValidUTF8(it.Content, ""), contentBytes)
	it.Author = cutRunes(strings.ToValidUTF8(it.Author, ""), authorRunes)
	it.Link = strings.ToValidUTF8(it.Link, "")
	it.PubDate = strings.ToValidUTF8(it.PubDate, "")

	categories := make([]string, min(len(it.Categories), categoryCount))
	for i := range categories {
		categories[i] = cutRunes(strings.ToValidUTF8(it.Categories[i], ""), categoryRunes)
	}

	it.Categories = categories

	return it
}

func cutRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}

	for i := range text {
		if limit == 0 {
			return text[:i]
		}

		limit--
	}

	return text
}

func cutBytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}

	for !utf8.RuneStart(text[limit]) {
		limit--
	}

	return text[:limit]
}
