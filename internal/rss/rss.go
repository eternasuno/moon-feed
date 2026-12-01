// Package rss renders a feed's output items as RSS 2.0.
package rss

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
)

type document struct {
	XMLName   xml.Name `xml:"rss"`
	Version   string   `xml:"version,attr"`
	ContentNS string   `xml:"xmlns:content,attr"`
	DCNS      string   `xml:"xmlns:dc,attr"`
	AtomNS    string   `xml:"xmlns:atom,attr"`
	Channel   channel  `xml:"channel"`
}

type channel struct {
	Title         string   `xml:"title"`
	Link          string   `xml:"link"`
	Description   string   `xml:"description"`
	Language      string   `xml:"language,omitempty"`
	Image         *image   `xml:"image,omitempty"`
	SelfLink      atomLink `xml:"atom:link"`
	LastBuildDate string   `xml:"lastBuildDate"`
	Items         []entry  `xml:"item"`
}

type image struct {
	URL   string `xml:"url"`
	Title string `xml:"title"`
	Link  string `xml:"link"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type entry struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link,omitempty"`
	GUID        guid     `xml:"guid"`
	PubDate     string   `xml:"pubDate"`
	Description string   `xml:"description"`
	Content     *encoded `xml:"content:encoded,omitempty"`
	Creator     string   `xml:"dc:creator,omitempty"`
	Categories  []string `xml:"category"`
}

type guid struct {
	ID          string `xml:",chardata"`
	IsPermaLink bool   `xml:"isPermaLink,attr"`
}

type encoded struct {
	HTML string `xml:",cdata"`
}

// Render reads a feed and its published output from one database snapshot.
func Render(ctx context.Context, db *store.DB, feedID, appURL string, now time.Time) ([]byte, error) {
	var info source.Channel
	var entries []entry
	err := db.ReadTx(ctx, func(tx *sql.Tx) error {
		var err error
		info, err = readChannel(ctx, tx, feedID)
		if err != nil {
			return err
		}

		entries, err = readEntries(ctx, tx, feedID)

		return err
	})
	if err != nil {
		return nil, err
	}

	return encodeDocument(info, entries, appURL+"/feeds/"+feedID+".xml", now)
}

func encodeDocument(info source.Channel, entries []entry, selfURL string, now time.Time) ([]byte, error) {
	doc := document{
		Version:   "2.0",
		ContentNS: "http://purl.org/rss/1.0/modules/content/",
		DCNS:      "http://purl.org/dc/elements/1.1/",
		AtomNS:    "http://www.w3.org/2005/Atom",
		Channel: channel{
			Title:         info.Title,
			Link:          info.Link,
			Description:   info.Description,
			Language:      info.Language,
			SelfLink:      atomLink{Href: selfURL, Rel: "self", Type: "application/rss+xml"},
			LastBuildDate: now.Format(time.RFC1123Z),
			Items:         entries,
		},
	}
	if info.Image != "" {
		doc.Channel.Image = &image{URL: info.Image, Title: info.Title, Link: info.Link}
	}

	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode RSS: %w", err)
	}

	return append(append([]byte(xml.Header), body...), '\n'), nil
}

func readChannel(ctx context.Context, tx *sql.Tx, feedID string) (source.Channel, error) {
	var data []byte
	var info source.Channel
	err := tx.QueryRowContext(ctx, `SELECT channel_json FROM feeds WHERE id = ?`, feedID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return info, apperr.ErrNotFound
	}

	if err != nil {
		return info, fmt.Errorf("read RSS channel: %w", err)
	}

	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("decode RSS channel: %w", err)
	}

	return info, nil
}

func readEntries(ctx context.Context, tx *sql.Tx, feedID string) ([]entry, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT o.id, o.status, o.item_json, o.error, o.created_at
		FROM tracked_items AS t
		JOIN output_items AS o ON o.tracked_item_id = t.id
		WHERE t.feed_id = ? AND o.status IN (?, ?)
		ORDER BY t.position`, feedID, item.StatusProcessed, item.StatusFailed)
	if err != nil {
		return nil, fmt.Errorf("read RSS output items: %w", err)
	}

	defer func() { _ = rows.Close() }()
	var entries []entry
	for rows.Next() {
		var id string
		var status item.Status
		var data []byte
		var failure sql.NullString
		var createdAt int64
		if err := rows.Scan(&id, &status, &data, &failure, &createdAt); err != nil {
			return nil, fmt.Errorf("scan RSS output item: %w", err)
		}

		entry, err := renderEntry(id, status, data, failure.String, createdAt)
		if err != nil {
			return nil, err
		}

		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate RSS output items: %w", err)
	}

	return entries, nil
}

func renderEntry(id string, status item.Status, data []byte, failure string, createdAt int64) (entry, error) {
	var it item.Item
	if err := json.Unmarshal(data, &it); err != nil {
		return entry{}, fmt.Errorf("decode RSS output item %q: %w", id, err)
	}

	published := time.UnixMilli(createdAt).UTC()
	if it.PubDate != "" {
		var err error
		published, err = time.Parse(time.RFC3339, it.PubDate)
		if err != nil {
			return entry{}, fmt.Errorf("parse RSS output item %q publication date: %w", id, err)
		}
	}

	description := it.Description
	if description == "" {
		description = html.EscapeString(item.PlainText(it.Content, 300))
	}

	if status == item.StatusFailed {
		description = "[Moonfeed] Processing failed: " + html.EscapeString(failure) + "<br><br>" + description
	}

	result := entry{
		Title:       it.Title,
		Link:        it.Link,
		GUID:        guid{ID: id},
		PubDate:     published.Format(time.RFC1123Z),
		Description: description,
		Creator:     it.Author,
		Categories:  it.Categories,
	}
	if it.Content != "" {
		result.Content = &encoded{HTML: it.Content}
	}

	return result, nil
}
