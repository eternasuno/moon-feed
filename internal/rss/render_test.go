package rss_test

import (
	"encoding/xml"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/rss"
)

type renderedLink struct {
	XMLName xml.Name
	Value   string `xml:",chardata"`
	Href    string `xml:"href,attr"`
	Rel     string `xml:"rel,attr"`
	Type    string `xml:"type,attr"`
}

type renderedItem struct {
	GUID struct {
		Value       string `xml:",chardata"`
		IsPermaLink string `xml:"isPermaLink,attr"`
	} `xml:"guid"`
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
}

func TestRenderRSS(t *testing.T) {
	ch := rss.Channel{
		Title: "Feed <&\x01", Link: "https://example.com/?x=1&y=2\uffff", Description: "<b>Feed</b><script>bad()</script>",
		Items: []rss.Item{
			{GUID: "one<&", Title: "Item\x00 <&", Link: "https://example.com/1", Description: "<em>Keep</em><script>bad()</script>\x01", PubDate: -1000},
			{GUID: "two", Title: "Second"},
		},
	}
	selfURL := "https://example.com/rss/id.xml?x=1&y=2"
	built := time.Date(2026, 12, 2, 4, 0, 0, 0, time.FixedZone("UTC+1", 3600))
	body, err := rss.Render(ch, selfURL, built, 4096)
	if err != nil {
		t.Fatal(err)
	}

	var doc struct {
		XMLName       xml.Name       `xml:"rss"`
		Version       string         `xml:"version,attr"`
		Title         string         `xml:"channel>title"`
		Links         []renderedLink `xml:"channel>link"`
		Description   string         `xml:"channel>description"`
		LastBuildDate string         `xml:"channel>lastBuildDate"`
		Items         []renderedItem `xml:"channel>item"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}

	if doc.Version != "2.0" || doc.Title != "Feed <&" ||
		doc.Description != "<b>Feed</b>" || doc.LastBuildDate != "Wed, 02 Dec 2026 03:00:00 +0000" {
		t.Errorf("unexpected RSS channel: %+v", doc)
	}

	assertChannelLinks(t, doc.Links, selfURL)
	assertRenderedItems(t, doc.Items)
}

func assertChannelLinks(t *testing.T, links []renderedLink, selfURL string) {
	t.Helper()
	if len(links) != 2 {
		t.Fatalf("got %d channel links, want 2", len(links))
	}

	if got := links[0]; got.XMLName.Space != "" || got.Value != "https://example.com/?x=1&y=2" {
		t.Errorf("unexpected channel link: %+v", got)
	}

	if got := links[1]; got.XMLName.Space != "http://www.w3.org/2005/Atom" ||
		got.Href != selfURL || got.Rel != "self" || got.Type != "application/rss+xml" {
		t.Errorf("unexpected Atom self link: %+v", got)
	}
}

func assertRenderedItems(t *testing.T, items []renderedItem) {
	t.Helper()
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}

	first := items[0]
	if first.GUID.Value != "one<&" || first.GUID.IsPermaLink != "false" || first.Title != "Item <&" ||
		first.Link != "https://example.com/1" || first.Description != "<em>Keep</em>" ||
		first.PubDate != "Wed, 31 Dec 1969 23:59:59 +0000" {
		t.Errorf("unexpected first RSS item: %+v", first)
	}

	if items[1].GUID.Value != "two" {
		t.Errorf("second item guid = %q, want two", items[1].GUID.Value)
	}
}

func TestRenderSizeLimit(t *testing.T) {
	ch := rss.Channel{Title: "Feed", Description: "café & tea"}
	body, err := rss.Render(ch, "", time.Time{}, 4096)
	if err != nil {
		t.Fatal(err)
	}

	exact, err := rss.Render(ch, "", time.Time{}, len(body))
	if err != nil || string(exact) != string(body) {
		t.Fatalf("Render at exactly %d bytes = (%q, %v)", len(body), exact, err)
	}

	limit := len(body) - 1
	tooLarge, err := rss.Render(ch, "", time.Time{}, limit)
	if err == nil || tooLarge != nil {
		t.Fatalf("Render at %d bytes = (%q, %v), want error and no XML", limit, tooLarge, err)
	}
}

func TestETag(t *testing.T) {
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := rss.ETag([]byte("abc")); got != want {
		t.Fatalf("ETag = %q, want %q", got, want)
	}
}
