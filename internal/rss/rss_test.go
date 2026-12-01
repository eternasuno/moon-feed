package rss_test

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/mmcdole/gofeed"
)

var updateGolden = flag.Bool("update", false, "update RSS golden files")

const (
	appURL = "https://moonfeed.example"
	feedID = "feed"
)

func TestRenderOutputRSS(t *testing.T) {
	db := openStore(t)
	builtAt := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	seedOutputs(t, db, builtAt.UnixMilli())
	body, err := rss.Render(t.Context(), db, feedID, appURL)
	if err != nil {
		t.Fatal(err)
	}

	parsed, err := gofeed.NewParser().Parse(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	assertChannel(t, parsed, builtAt)
	assertItems(t, parsed.Items)
	assertGolden(t, body)
}

func TestRenderBuildDateTracksPublishedUpdates(t *testing.T) {
	db := openStore(t)
	seedOutputs(t, db, 9000)
	if _, err := db.Write.ExecContext(t.Context(), `
		UPDATE output_items SET updated_at = CASE id WHEN 'out-e' THEN 10000 ELSE 11000 END
		WHERE id IN ('out-e', 'out-c')`); err != nil {
		t.Fatal(err)
	}

	body, err := rss.Render(t.Context(), db, feedID, appURL)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(body, []byte("<lastBuildDate>Thu, 01 Jan 1970 00:00:10 +0000</lastBuildDate>")) {
		t.Fatalf("RSS should use the latest published output update: %s", body)
	}

	again, err := rss.Render(t.Context(), db, feedID, appURL)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(body, again) {
		t.Fatal("rendering the same snapshot produced different RSS bytes")
	}
}

func TestRenderMissingFeed(t *testing.T) {
	db := openStore(t)
	_, err := rss.Render(t.Context(), db, "missing", appURL)
	if !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("Render error = %v, want ErrNotFound", err)
	}
}

func TestRenderEmptyChannelFields(t *testing.T) {
	db := openStore(t)
	insertFeed(t, db, `{"title":"","link":"https://source.example","description":"Summary"}`)
	body, err := rss.Render(t.Context(), db, feedID, appURL)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(body, []byte("<title></title>")) {
		t.Fatalf("RSS channel should contain an empty title: %s", body)
	}

	for _, tag := range []string{"<language", "<image", "<item"} {
		if bytes.Contains(body, []byte(tag)) {
			t.Errorf("RSS unexpectedly contains %q: %s", tag, body)
		}
	}
}

func assertChannel(t *testing.T, parsed *gofeed.Feed, builtAt time.Time) {
	t.Helper()
	if parsed.FeedType != "rss" || parsed.FeedVersion != "2.0" {
		t.Errorf("feed format = %s %s, want rss 2.0", parsed.FeedType, parsed.FeedVersion)
	}

	if parsed.Title != "News < Notes" || parsed.Link != "https://source.example" ||
		parsed.Description != "News & analysis" || parsed.Language != "en" {
		t.Errorf("unexpected channel metadata: %+v", parsed)
	}

	if parsed.FeedLink != appURL+"/feeds/"+feedID+".xml" || parsed.Updated != builtAt.Format(time.RFC1123Z) {
		t.Errorf("channel self link = %q and last build date = %q", parsed.FeedLink, parsed.Updated)
	}

	if parsed.Image == nil || parsed.Image.URL != "https://source.example/logo.png" || parsed.Image.Title != parsed.Title {
		t.Errorf("unexpected channel image: %+v", parsed.Image)
	}
}

func assertItems(t *testing.T, items []*gofeed.Item) {
	t.Helper()
	want := []struct{ guid, title, description, published string }{
		{"out-a", "A < headline", "<p>Original &amp; complete.</p>", "Mon, 30 Nov 2026 09:00:00 +0000"},
		{"out-b", "B", "[Moonfeed] Processing failed: bad &lt;tag&gt; &amp; input<br><br>B fallback", "Thu, 01 Jan 1970 00:00:02 +0000"},
		{"out-e", "E", "[Moonfeed] Processing failed: latest error<br><br>E original", "Thu, 01 Jan 1970 00:00:05 +0000"},
	}
	if len(items) != len(want) {
		t.Fatalf("got %d items, want %d", len(items), len(want))
	}

	for i, expected := range want {
		got := items[i]
		if got.GUID != expected.guid || got.Title != expected.title || got.Description != expected.description || got.Published != expected.published {
			t.Errorf("item %d = (%q, %q, %q, %q), want %+v", i, got.GUID, got.Title, got.Description, got.Published, expected)
		}
	}

	a := items[0]
	if a.Link != "https://source.example/a?x=1&y=2" || a.Content != "<p>One ]]> two ]]> three</p>" ||
		!slices.Equal(a.Categories, []string{"news", "analysis"}) || len(a.Authors) != 1 || a.Authors[0].Name != "A. Writer" {
		t.Errorf("unexpected item A fields: %+v", a)
	}
}

func assertGolden(t *testing.T, body []byte) {
	t.Helper()
	const path = "testdata/output.golden"
	if *updateGolden {
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(body, want) {
		t.Errorf("RSS differs from %s\ngot:\n%s\nwant:\n%s", path, body, want)
	}
}

func openStore(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	return db
}

func insertFeed(t *testing.T, db *store.DB, channelJSON string) {
	t.Helper()
	if _, err := db.Write.ExecContext(t.Context(), `
		INSERT INTO feeds (id, name, channel_json, options_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, feedID, "Admin name", channelJSON, "{}", 0, 0); err != nil {
		t.Fatal(err)
	}
}

func seedOutputs(t *testing.T, db *store.DB, failedUpdatedAt int64) {
	t.Helper()
	insertFeed(t, db, `{"title":"News < Notes","link":"https://source.example","description":"News & analysis","language":"en","image":"https://source.example/logo.png"}`)
	if _, err := db.Write.ExecContext(t.Context(), `
		INSERT INTO tracked_items (id, feed_id, dedup_key, position) VALUES
		(?, ?, ?, ?), (?, ?, ?, ?), (?, ?, ?, ?), (?, ?, ?, ?), (?, ?, ?, ?)`,
		"e", feedID, "id:e", 4, "d", feedID, "id:d", 3, "b", feedID, "id:b", 1,
		"c", feedID, "id:c", 2, "a", feedID, "id:a", 0); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Write.ExecContext(t.Context(), `
		INSERT INTO output_items (id, tracked_item_id, status, item_json, error, created_at, updated_at) VALUES
		(?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?)`,
		"out-e", "e", "failed", `{"title":"E","description":"E original"}`, "latest error", 5000, failedUpdatedAt,
		"out-c", "c", "filtered", `{"title":"C"}`, nil, 3000, 3000,
		"out-b", "b", "failed", `{"title":"B","content":"<p>B fallback</p>"}`, "bad <tag> & input", 2000, 2000,
		"out-a", "a", "processed", `{"title":"A < headline","link":"https://source.example/a?x=1&y=2","description":"<p>Original &amp; complete.</p>","content":"<p>One ]]> two ]]> three</p>","author":"A. Writer","categories":["news","analysis"],"pubDate":"2026-11-30T09:00:00Z"}`, nil, 1000, 1000); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Write.ExecContext(t.Context(), `
		INSERT INTO jobs (id, tracked_item_id, input_json, created_at) VALUES (?, ?, ?, ?), (?, ?, ?, ?)`,
		"job-d", "d", `{"title":"D"}`, 4000, "job-e", "e", `{"title":"E rerun input"}`, 6000); err != nil {
		t.Fatal(err)
	}
}
