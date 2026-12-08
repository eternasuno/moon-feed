package rss

import "github.com/microcosm-cc/bluemonday"

var previewPolicy = newPreviewPolicy()

func newPreviewPolicy() *bluemonday.Policy {
	policy := bluemonday.UGCPolicy()
	policy.AllowRelativeURLs(false)
	policy.AddTargetBlankToFullyQualifiedLinks(true)
	policy.RequireNoReferrerOnLinks(true)

	return policy
}

// Preview returns a copy of ch with descriptions sanitized for inline display in the web UI.
func Preview(ch Channel) Channel {
	items := make([]Item, len(ch.Items))
	for i, item := range ch.Items {
		item.Description = previewPolicy.Sanitize(item.Description)
		items[i] = item
	}

	ch.Description = previewPolicy.Sanitize(ch.Description)
	ch.Items = items

	return ch
}
