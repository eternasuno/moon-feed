package rss_test

import (
	"testing"

	"github.com/eternasuno/moon-feed/internal/rss"
)

func TestSanitizePreviewDescription(t *testing.T) {
	for _, test := range []struct{ name, description, want string }{
		{"script and event handler", `<p onclick="x()">Channel</p><script>alert(1)</script>`, `<p>Channel</p>`},
		{"links and images", `<a href="https://example.test/a">abs</a> <a href="/relative">rel</a><img src="https://example.test/i.png" style="width:1px">`,
			`<a href="https://example.test/a" rel="nofollow noreferrer noopener" target="_blank">abs</a> rel<img src="https://example.test/i.png">`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := rss.SanitizePreviewDescription(test.description); got != test.want {
				t.Errorf("description = %q, want %q", got, test.want)
			}
		})
	}
}
