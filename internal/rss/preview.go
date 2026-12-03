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

// PreviewHTML sanitizes a description for inline display in the web UI: the output policy minus relative
// URLs, with links opening in a new tab without a referrer.
func PreviewHTML(html string) string {
	return previewPolicy.Sanitize(html)
}

// Preview returns a copy of ch with every description passed through PreviewHTML.
func Preview(ch Channel) Channel {
	items := make([]Item, len(ch.Items))
	for i, item := range ch.Items {
		item.Description = PreviewHTML(item.Description)
		items[i] = item
	}

	ch.Description = PreviewHTML(ch.Description)
	ch.Items = items

	return ch
}
