package rss_test

import (
	"bytes"
	_ "embed"
	"errors"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/store"
)

//go:embed testdata/output.golden
var outputGolden []byte

const (
	appURL = "https://moonfeed.example"
	feedID = "feed"
)

func TestRenderOutputRSS(t *testing.T) {
	db := openStore(t)
	builtAt := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	seedOutputs(t, db, builtAt.UnixMilli())
	body, err := (&rss.Renderer{DB: db, AppURL: appURL}).Render(t.Context(), feedID)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(body, outputGolden) {
		t.Errorf("RSS differs from testdata/output.golden\ngot:\n%s\nwant:\n%s", body, outputGolden)
	}
}

func TestRenderBuildDateTracksPublishedUpdates(t *testing.T) {
	db := openStore(t)
	seedOutputs(t, db, 9000)
	if _, err := db.Write.ExecContext(t.Context(), `
		UPDATE output_items SET updated_at = CASE id WHEN 'out-e' THEN 10000 ELSE 11000 END
		WHERE id IN ('out-e', 'out-c')`); err != nil {
		t.Fatal(err)
	}

	body, err := (&rss.Renderer{DB: db, AppURL: appURL}).Render(t.Context(), feedID)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(body, []byte("<lastBuildDate>Thu, 01 Jan 1970 00:00:10 +0000</lastBuildDate>")) {
		t.Fatalf("RSS should use the latest published output update: %s", body)
	}
}

func TestRenderMissingFeed(t *testing.T) {
	db := openStore(t)
	_, err := (&rss.Renderer{DB: db, AppURL: appURL}).Render(t.Context(), "missing")
	if !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("Render error = %v, want ErrNotFound", err)
	}
}

func TestRenderEmptyChannelFields(t *testing.T) {
	db := openStore(t)
	insertFeed(t, db, `{"title":"","link":"https://source.example","description":"Summary"}`)
	body, err := (&rss.Renderer{DB: db, AppURL: appURL}).Render(t.Context(), feedID)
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

func openStore(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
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
		"e", feedID, "e", 4, "d", feedID, "d", 3, "b", feedID, "b", 1,
		"c", feedID, "c", 2, "a", feedID, "a", 0); err != nil {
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
