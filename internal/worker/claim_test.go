package worker_test

import (
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/worker"
)

func newPool(t *testing.T) (*worker.Pool, *clock.Fake, string) {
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

	c := clock.NewFake(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	pool := &worker.Pool{DB: db, Clock: c, NewID: ids.Sequence(), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	feedID := pool.NewID()
	now := c.Now().UnixMilli()
	execSQL(t, pool, `INSERT INTO feeds VALUES (?, ?, ?, ?, ?, ?)`,
		feedID, "My feed", `{"title":"Channel","link":"https://example.test/home"}`, "{}", now, now)
	execSQL(t, pool, `INSERT INTO feed_sources VALUES (?, ?, ?, ?, ?)`,
		pool.NewID(), feedID, source.KindRSSURL, "https://example.test/rss", now)

	return pool, c, feedID
}

func execSQL(t *testing.T, p *worker.Pool, query string, args ...any) {
	t.Helper()
	if _, err := p.DB.Write.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func seedTracked(t *testing.T, p *worker.Pool, feedID, title string) string {
	t.Helper()
	id := p.NewID()
	entry := source.NewEntry(item.Item{Title: title})
	execSQL(t, p, `INSERT INTO tracked_items VALUES (?, ?, ?, ?)`, id, feedID, entry.Key, 0)

	return id
}

func seedJob(t *testing.T, p *worker.Pool, trackedID string, input item.Item) string {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}

	id := p.NewID()
	execSQL(t, p, `INSERT INTO jobs VALUES (?, ?, ?, NULL, ?)`, id, trackedID, string(body), p.Clock.Now().UnixMilli())

	return id
}

func takeJob(t *testing.T, p *worker.Pool) *worker.Claim {
	t.Helper()
	claim, err := p.Claim(t.Context())
	if err != nil || claim == nil {
		t.Fatalf("Claim = %v, %v, want a job", claim, err)
	}

	return claim
}

func claimedAt(t *testing.T, p *worker.Pool, jobID string) sql.NullInt64 {
	t.Helper()
	var at sql.NullInt64
	if err := p.DB.Read.QueryRowContext(t.Context(), `SELECT claimed_at FROM jobs WHERE id = ?`, jobID).Scan(&at); err != nil {
		t.Fatal(err)
	}

	return at
}

func TestClaimCapturesCurrentProcessorAndFeed(t *testing.T) {
	p, c, feedID := newPool(t)
	trackedID := seedTracked(t, p, feedID, "a")
	jobID := seedJob(t, p, trackedID, item.Item{Title: "upstream"})
	execSQL(t, p, `INSERT INTO feed_processors VALUES (?, ?, ?, ?)`, p.NewID(), feedID, "original", c.Now().UnixMilli())
	execSQL(t, p, `UPDATE feed_processors SET code = ? WHERE feed_id = ?`, "before claim", feedID)
	claim := takeJob(t, p)
	execSQL(t, p, `UPDATE feed_processors SET code = ? WHERE feed_id = ?`, "after claim", feedID)

	if claim.JobID != jobID || claim.TrackedItemID != trackedID || claim.FeedID != feedID {
		t.Fatalf("unexpected claim identity: %+v", claim)
	}

	wantFeed := sandbox.FeedInfo{Name: "My feed", URL: "https://example.test/rss", Title: "Channel", Link: "https://example.test/home"}
	req := claim.Request
	if req.Code != "before claim" || req.Feed != wantFeed || req.Item.Title != "upstream" || req.Item.Categories == nil {
		t.Fatalf("unexpected request: %+v", req)
	}

	if at := claimedAt(t, p, jobID); !at.Valid || at.Int64 != c.Now().UnixMilli() {
		t.Fatalf("unexpected claim timestamp: %+v", at)
	}
}

func TestClaimWithoutProcessorOrRSSURL(t *testing.T) {
	p, _, feedID := newPool(t)
	execSQL(t, p, `UPDATE feed_sources SET kind = ?, value = ? WHERE feed_id = ?`, "script", "source code", feedID)
	seedJob(t, p, seedTracked(t, p, feedID, "a"), item.Item{Title: "upstream"})

	if req := takeJob(t, p).Request; req.Code != "" || req.Feed.URL != "" {
		t.Fatalf("unexpected request: %+v", req)
	}
}

func TestConcurrentClaimsAreUnique(t *testing.T) {
	p, _, feedID := newPool(t)
	counts := make(map[string]int)
	for _, key := range []string{"a", "b", "c"} {
		counts[seedJob(t, p, seedTracked(t, p, feedID, key), item.Item{Title: key})] = 0
	}

	start := make(chan struct{})
	claimed := make(chan string, 8)
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			<-start
			claim, err := p.Claim(t.Context())
			if err != nil {
				t.Error(err)
			}

			if claim != nil {
				claimed <- claim.JobID
			}
		})
	}

	close(start)
	workers.Wait()
	close(claimed)
	for id := range claimed {
		counts[id]++
	}

	if len(counts) != 3 {
		t.Fatalf("unexpected jobs claimed: %v", counts)
	}

	for id, count := range counts {
		if count != 1 {
			t.Errorf("job %s claimed %d times, want 1", id, count)
		}
	}
}

func TestRecoverMakesClaimedJobAvailable(t *testing.T) {
	p, _, feedID := newPool(t)
	seedJob(t, p, seedTracked(t, p, feedID, "a"), item.Item{Title: "upstream"})
	before := takeJob(t, p)
	if claim, err := p.Claim(t.Context()); err != nil || claim != nil {
		t.Fatalf("Claim = %v, %v, want empty queue", claim, err)
	}

	if err := p.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}

	if at := claimedAt(t, p, before.JobID); at.Valid {
		t.Fatalf("job is still claimed: %+v", at)
	}

	if after := takeJob(t, p); after.JobID != before.JobID {
		t.Fatalf("recovered job = %s, want %s", after.JobID, before.JobID)
	}
}
