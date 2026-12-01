package item_test

import (
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/item"
)

func TestSanitize(t *testing.T) {
	tests := []struct {
		name   string
		markup string
		keep   []string
		remove []string
	}{
		{
			"unsafe tags and attributes",
			`<p onclick="bad()" class="feed" style="color:red">Safe<em> text</em></p><script>bad()</script><style>p{color:red}</style>`,
			[]string{`<p>Safe<em> text</em></p>`},
			[]string{"script", "bad()", "onclick", "class=", "style", "color:red"},
		},
		{
			"link URLs",
			`<a href="javascript:bad()">JS</a><a href="mailto:a@example.com">Mail</a><a href="/path">Relative</a><a href="//example.com">Network</a><a href="https://example.com/" rel="opener">Safe</a>`,
			[]string{`<a href="https://example.com/" rel="noopener noreferrer">Safe</a>`, "JS", "Mail", "Relative", "Network"},
			[]string{"javascript:", "mailto:", `href="/`, `rel="opener"`},
		},
		{
			"responsive images",
			`<figure><picture><source srcset="https://example.com/a.webp 1x, https://example.com/b.webp 2x"><img src="https://example.com/a.png" srcset="https://example.com/a.png, https://example.com/b.png 2x" loading="lazy"></picture><figcaption>A</figcaption></figure>`,
			[]string{"<figure><picture><source", `srcset="https://example.com/a.webp 1x, https://example.com/b.webp 2x"`,
				`srcset="https://example.com/a.png, https://example.com/b.png 2x"`, `loading="lazy"`, "<figcaption>A</figcaption></figure>"},
			nil,
		},
		{
			"image URL filtering",
			`<img src="data:text/html,bad" alt="A"><img src="data:image/png;base64,AAAA" srcset="data:image/png;base64,AAAA 1x, https://example.com/a.png 2x"><img srcset="https://example.com/a.png 1x, javascript:bad() 2x"><source srcset="ftp://example.com/a.png">`,
			[]string{`src="data:image/png;base64,AAAA"`, `srcset="data:image/png;base64,AAAA 1x, https://example.com/a.png 2x"`},
			[]string{"data:text/html", "javascript:", "ftp://"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := item.Sanitize(item.Item{Title: "<b>title</b>", Content: tc.markup, Description: tc.markup})
			if got.Title != "<b>title</b>" || got.Description != got.Content {
				t.Fatalf("Sanitize() returned title %q, description %q, content %q", got.Title, got.Description, got.Content)
			}

			for _, keep := range tc.keep {
				if !strings.Contains(got.Content, keep) {
					t.Errorf("Sanitize() = %q; missing %q", got.Content, keep)
				}
			}

			for _, remove := range tc.remove {
				if strings.Contains(got.Content, remove) {
					t.Errorf("Sanitize() = %q; contains %q", got.Content, remove)
				}
			}
		})
	}
}

func TestPlainText(t *testing.T) {
	tests := []struct {
		name  string
		html  string
		limit int
		want  string
	}{
		{"tags and entities", "<p>A&nbsp; &amp; B</p>\n <p>世界</p><script>hidden</script>", 50, "A & B 世界"},
		{"literal entity", "&amp;lt;", 50, "&lt;"},
		{"rune boundary", "<em>界é後</em>", 2, "界é"},
		{"zero limit", "A", 0, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := item.PlainText(tc.html, tc.limit); got != tc.want {
				t.Fatalf("PlainText() = %q; want %q", got, tc.want)
			}
		})
	}
}
