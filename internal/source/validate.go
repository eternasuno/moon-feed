package source

import (
	"net/url"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

// Validate checks that src has a known kind and a usable value.
func Validate(src Source) error {
	if src.Kind != KindRSSURL {
		return apperr.Validation("source.kind", "unsupported source kind")
	}

	if !IsHTTPURL(src.Value) {
		return apperr.Validation("source.value", "must be an absolute http(s) URL")
	}

	return nil
}

// IsHTTPURL reports whether raw is an absolute http or https URL with a host.
func IsHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}

	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
