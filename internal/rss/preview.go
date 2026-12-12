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

// SanitizePreviewDescription sanitizes a description for inline display in the web UI.
func SanitizePreviewDescription(description string) string {
	return previewPolicy.Sanitize(description)
}
