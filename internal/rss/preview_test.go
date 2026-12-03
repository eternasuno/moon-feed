package rss_test

import (
	"testing"

	"github.com/eternasuno/moon-feed/internal/rss"
)

func TestPreviewSanitizesDescriptions(t *testing.T) {
	ch := rss.Channel{
		Description: `<p onclick="x()">Channel</p><script>alert(1)</script>`,
		Items: []rss.Item{{
			GUID:        "guid",
			Description: `<a href="https://example.test/a">abs</a> <a href="/relative">rel</a><img src="https://example.test/i.png" style="width:1px">`,
		}},
	}
	got := rss.Preview(ch)
	if got.Description != `<p>Channel</p>` {
		t.Errorf("channel description = %q", got.Description)
	}

	want := `<a href="https://example.test/a" rel="nofollow noreferrer noopener" target="_blank">abs</a> rel<img src="https://example.test/i.png">`
	if got.Items[0].Description != want || got.Items[0].GUID != "guid" {
		t.Errorf("item = %+v, want description %q", got.Items[0], want)
	}

	if ch.Items[0].Description == want {
		t.Error("Preview modified its input")
	}
}
