package rss

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/microcosm-cc/bluemonday"
)

const atomNamespace = "http://www.w3.org/2005/Atom"

// ErrNotRendered reports XML that Render did not produce.
var ErrNotRendered = errors.New("rendered RSS has no self link")

var descriptionPolicy = bluemonday.UGCPolicy()

type document struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	AtomNS  string     `xml:"xmlns:atom,attr"`
	Channel xmlChannel `xml:"channel"`
}

type xmlChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	SelfLink    atomLink  `xml:"atom:link"`
	Items       []xmlItem `xml:"item"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type xmlItem struct {
	GUID        xmlGUID `xml:"guid"`
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	Description string  `xml:"description"`
	PubDate     string  `xml:"pubDate"`
}

type xmlGUID struct {
	Value       string `xml:",chardata"`
	IsPermaLink bool   `xml:"isPermaLink,attr"`
}

// Render encodes the channel as RSS 2.0, including the XML header. It omits lastBuildDate so equal
// arguments give identical bytes; Stamp adds the date on publication.
func Render(ch Channel, selfURL string) ([]byte, error) {
	var output bytes.Buffer
	output.WriteString(xml.Header)

	doc := document{
		Version: "2.0",
		AtomNS:  atomNamespace,
		Channel: xmlChannel{
			Title:       cleanXML(ch.Title),
			Link:        cleanXML(ch.Link),
			Description: cleanXML(descriptionPolicy.Sanitize(ch.Description)),
			SelfLink:    atomLink{Href: cleanXML(selfURL), Rel: "self", Type: "application/rss+xml"},
			Items:       renderItems(ch.Items),
		},
	}
	encoder := xml.NewEncoder(&output)
	if err := encoder.Encode(doc); err != nil {
		return nil, fmt.Errorf("encode RSS: %w", err)
	}

	return output.Bytes(), nil
}

func renderItems(items []Item) []xmlItem {
	entries := make([]xmlItem, 0, len(items))
	for _, item := range items {
		entries = append(entries, xmlItem{
			GUID:        xmlGUID{Value: item.GUID},
			Title:       cleanXML(item.Title),
			Link:        cleanXML(item.Link),
			Description: cleanXML(descriptionPolicy.Sanitize(item.Description)),
			PubDate:     time.UnixMilli(item.PubDate).UTC().Format(time.RFC1123Z),
		})
	}

	return entries
}

func cleanXML(text string) string {
	return strings.Map(func(r rune) rune {
		if forbiddenXML(r) {
			return -1
		}

		return r
	}, text)
}

// Stamp inserts lastBuildDate into XML produced by Render.
func Stamp(xml []byte, built time.Time) (string, error) {
	// Text is escaped, so the first closing tag is the channel's self link.
	const selfLinkEnd = "</atom:link>"
	index := bytes.Index(xml, []byte(selfLinkEnd))
	if index < 0 {
		return "", ErrNotRendered
	}

	at := index + len(selfLinkEnd)
	date := "<lastBuildDate>" + built.UTC().Format(time.RFC1123Z) + "</lastBuildDate>"

	var output strings.Builder
	output.Grow(len(xml) + len(date))
	output.Write(xml[:at])
	output.WriteString(date)
	output.Write(xml[at:])

	return output.String(), nil
}

// ETag returns the lowercase hexadecimal SHA-256 digest of the XML from Render, before Stamp.
func ETag(xml []byte) string {
	digest := sha256.Sum256(xml)

	return hex.EncodeToString(digest[:])
}
