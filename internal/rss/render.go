package rss

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/microcosm-cc/bluemonday"
)

const atomNamespace = "http://www.w3.org/2005/Atom"

var descriptionPolicy = bluemonday.UGCPolicy()

type document struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	AtomNS  string     `xml:"xmlns:atom,attr"`
	Channel xmlChannel `xml:"channel"`
}

type xmlChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	SelfLink      atomLink  `xml:"atom:link"`
	LastBuildDate string    `xml:"lastBuildDate"`
	Items         []xmlItem `xml:"item"`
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

// Render encodes the channel as RSS 2.0 within maxBytes, including the XML header.
func Render(ch Channel, selfURL string, built time.Time, maxBytes int) ([]byte, error) {
	output := &xmlOutput{maxBytes: maxBytes}
	if _, err := output.Write([]byte(xml.Header)); err != nil {
		return nil, err
	}

	doc := document{
		Version: "2.0",
		AtomNS:  atomNamespace,
		Channel: xmlChannel{
			Title:         cleanXML(ch.Title),
			Link:          cleanXML(ch.Link),
			Description:   cleanXML(descriptionPolicy.Sanitize(ch.Description)),
			SelfLink:      atomLink{Href: cleanXML(selfURL), Rel: "self", Type: "application/rss+xml"},
			LastBuildDate: built.UTC().Format(time.RFC1123Z),
			Items:         renderItems(ch.Items),
		},
	}
	encoder := xml.NewEncoder(output)
	if err := encoder.Encode(doc); err != nil {
		return nil, fmt.Errorf("encode RSS: %w", err)
	}

	return output.buffer.Bytes(), nil
}

func renderItems(items []Item) []xmlItem {
	entries := make([]xmlItem, 0, len(items))
	for _, item := range items {
		entries = append(entries, xmlItem{
			GUID:        xmlGUID{Value: cleanXML(item.GUID)},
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

type xmlOutput struct {
	buffer   bytes.Buffer
	maxBytes int
}

func (out *xmlOutput) Write(data []byte) (int, error) {
	if len(data) > out.maxBytes-out.buffer.Len() {
		return 0, fmt.Errorf("RSS output exceeds %d bytes", out.maxBytes)
	}

	return out.buffer.Write(data)
}

// ETag returns the lowercase hexadecimal SHA-256 digest of the rendered XML.
func ETag(xml []byte) string {
	digest := sha256.Sum256(xml)

	return hex.EncodeToString(digest[:])
}
