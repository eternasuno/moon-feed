package feed

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
)

func TestFetchSchedule(t *testing.T) {
	r, c := openFetchRepo(t)
	checkNextFetch(t, r, time.Time{}, false)
	now := c.Now()
	first := createFetchFeed(t, r, Options{})
	c.Advance(time.Minute)
	second := createFetchFeed(t, r, Options{})
	c.Advance(time.Minute)
	future := createFetchFeed(t, r, Options{})
	futureAt := c.Now().Add(time.Minute)
	execFetchSQL(t, r, `UPDATE feed_state SET next_fetch_at = ? WHERE feed_id = ?`, futureAt.UnixMilli(), future.ID)
	firstDue := Due{FeedID: first.ID, Source: first.Source, NextFetchAt: first.State.NextFetchAt}
	secondDue := Due{FeedID: second.ID, Source: second.Source, NextFetchAt: second.State.NextFetchAt}
	checkNextFetch(t, r, now, true)
	checkDueFeeds(t, r, 1, firstDue)
	checkDueFeeds(t, r, 10, firstDue, secondDue)
	c.Advance(time.Minute)
	checkDueFeeds(t, r, 10, firstDue, secondDue, Due{FeedID: future.ID, Source: future.Source, NextFetchAt: futureAt.UnixMilli()})
}

func TestApplySuccessReconcilesTrackedItems(t *testing.T) {
	r, c := openFetchRepo(t)
	f := createFetchFeed(t, r, Options{})
	g := settings.Global{DefaultRetention: 3, DefaultFetchIntervalMin: 15}
	applyFetch(t, r, f, g, 2, fetchEntry("outside", "old"), fetchEntry("b", "old"))
	before := checkTracked(t, r, f, "outside", "b")
	seedFetchOutput(t, r, before[0], item.StatusFailed)
	execFetchSQL(t, r, `UPDATE jobs SET claimed_at = ? WHERE tracked_item_id = ?`, c.Now().UnixMilli(), before[1])
	job := readFetchJob(t, r, before[1])
	c.Advance(time.Minute)
	if err := r.ApplyFailure(t.Context(), f.ID, f.Source, "upstream error", g); err != nil {
		t.Fatal(err)
	}

	c.Advance(time.Minute)
	applyFetch(t, r, f, g, 2, fetchEntry("a", "new"), fetchEntry("b", "new"),
		fetchEntry("b", "duplicate"), fetchEntry("c", "new"), fetchEntry("d", "new"))
	current := checkTracked(t, r, f, "a", "b", "c")
	if current[1] != before[1] || readFetchJob(t, r, current[1]) != job {
		t.Fatal("retained item or its existing job changed")
	}

	checkFetchChildren(t, r, before[0], 0, 0)
	now := c.Now()
	checkFetchState(t, r, f, State{
		LastFetchAt: new(now.UnixMilli()), LastSuccessAt: new(now.UnixMilli()),
		NextFetchAt: now.Add(15 * time.Minute).UnixMilli(),
	})
	applyFetch(t, r, f, g, 1, fetchEntry("outside", "returned"))
	if returned := checkTracked(t, r, f, "outside"); returned[0] == before[0] {
		t.Fatal("re-entering item reused its old tracked ID")
	}
}

func TestApplySuccessDispatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status item.Status
		jobs   int
	}{
		{name: "no output", jobs: 1},
		{name: "failed output", status: item.StatusFailed, jobs: 1},
		{name: "processed output", status: item.StatusProcessed},
		{name: "filtered output", status: item.StatusFiltered},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, c := openFetchRepo(t)
			f := createFetchFeed(t, r, Options{})
			g := settings.Global{DefaultRetention: 1, DefaultFetchIntervalMin: 15}
			applyFetch(t, r, f, g, 1, fetchEntry("x", "old"))
			id := checkTracked(t, r, f, "x")[0]
			execFetchSQL(t, r, `DELETE FROM jobs WHERE tracked_item_id = ?`, id)
			outputs := 0
			if tc.status != "" {
				seedFetchOutput(t, r, id, tc.status)
				outputs++
			}

			c.Advance(time.Minute)
			entry := fetchEntry("x", "new")
			applyFetch(t, r, f, g, tc.jobs, entry)
			checkFetchChildren(t, r, id, tc.jobs, outputs)
			if tc.jobs == 1 {
				checkNewFetchJob(t, r, id, entry.Item, c.Now())
			}
		})
	}
}

func TestApplySuccessUsesCurrentRetention(t *testing.T) {
	r, _ := openFetchRepo(t)
	f := createFetchFeed(t, r, Options{})
	g := settings.Global{DefaultRetention: 3, DefaultFetchIntervalMin: 15}
	entries := []source.Entry{fetchEntry("a", "a"), fetchEntry("b", "b"), fetchEntry("c", "c")}
	applyFetch(t, r, f, g, 3, entries...)
	checkTracked(t, r, f, "a", "b", "c")
	g.DefaultRetention = 1
	applyFetch(t, r, f, g, 0, entries...)
	checkTracked(t, r, f, "a")
	execFetchSQL(t, r, `UPDATE feeds SET options_json = ? WHERE id = ?`, `{"max_items":2}`, f.ID)
	applyFetch(t, r, f, g, 1, entries...)
	checkTracked(t, r, f, "a", "b")
}

func TestApplyFailure(t *testing.T) {
	r, c := openFetchRepo(t)
	f := createFetchFeed(t, r, Options{})
	g := settings.Global{DefaultRetention: 1, DefaultFetchIntervalMin: 15}
	applyFetch(t, r, f, g, 1, fetchEntry("x", "old"))
	successAt := c.Now().UnixMilli()
	id := checkTracked(t, r, f, "x")[0]
	seedFetchOutput(t, r, id, item.StatusFailed)
	before := readFetchItems(t, r, f)
	job := readFetchJob(t, r, id)
	execFetchSQL(t, r, `UPDATE feeds SET options_json = ? WHERE id = ?`, `{"fetch_interval_min":30}`, f.ID)
	c.Advance(time.Minute)
	if err := r.ApplyFailure(t.Context(), f.ID, f.Source, "upstream error", g); err != nil {
		t.Fatal(err)
	}

	now := c.Now()
	checkFetchState(t, r, f, State{
		LastFetchAt: new(now.UnixMilli()), LastSuccessAt: &successAt, LastError: new("upstream error"),
		NextFetchAt: now.Add(30 * time.Minute).UnixMilli(),
	})
	checkSameFetchItems(t, r, f, before)
	if readFetchJob(t, r, id) != job {
		t.Fatal("failed fetch changed the existing job")
	}
}

func TestFetchIgnoresChangedSource(t *testing.T) {
	for _, change := range []source.Source{
		{Kind: source.KindRSSURL, Value: "https://example.com/new"},
		{Kind: "script", Value: "https://example.com/feed"},
	} {
		t.Run(change.Kind, func(t *testing.T) {
			r, c := openFetchRepo(t)
			f := createFetchFeed(t, r, Options{})
			g := settings.Global{DefaultRetention: 1, DefaultFetchIntervalMin: 15}
			applyFetch(t, r, f, g, 1, fetchEntry("x", "old"))
			execFetchSQL(t, r, `UPDATE feed_sources SET kind = ?, value = ? WHERE feed_id = ?`, change.Kind, change.Value, f.ID)
			before, items := readFetchState(t, r, f), readFetchItems(t, r, f)
			c.Advance(time.Minute)
			applyFetch(t, r, f, g, 0, fetchEntry("y", "stale"))
			checkFetchState(t, r, f, before)
			checkSameFetchItems(t, r, f, items)
			if err := r.ApplyFailure(t.Context(), f.ID, f.Source, "stale error", g); err != nil {
				t.Fatal(err)
			}

			checkFetchState(t, r, f, before)
			checkSameFetchItems(t, r, f, items)
		})
	}
}

func TestFetchIgnoresDeletedFeed(t *testing.T) {
	r, _ := openFetchRepo(t)
	f := createFetchFeed(t, r, Options{})
	if err := r.Delete(t.Context(), f.ID); err != nil {
		t.Fatal(err)
	}

	g := settings.Global{DefaultRetention: 1, DefaultFetchIntervalMin: 15}
	applyFetch(t, r, f, g, 0, fetchEntry("x", "stale"))
	if err := r.ApplyFailure(t.Context(), f.ID, f.Source, "stale error", g); err != nil {
		t.Fatal(err)
	}

	checkNextFetch(t, r, time.Time{}, false)
}

func TestApplySuccessCanceled(t *testing.T) {
	r, c := openFetchRepo(t)
	f := createFetchFeed(t, r, Options{})
	g := settings.Global{DefaultRetention: 1, DefaultFetchIntervalMin: 15}
	applyFetch(t, r, f, g, 1, fetchEntry("x", "old"))
	before, items := readFetchState(t, r, f), readFetchItems(t, r, f)
	c.Advance(time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := r.ApplySuccess(ctx, f.ID, f.Source, []source.Entry{fetchEntry("y", "new")}, g)
	if !errors.Is(err, context.Canceled) || got != 0 {
		t.Fatalf("canceled ApplySuccess() = (%d, %v), want (0, context.Canceled)", got, err)
	}

	checkFetchState(t, r, f, before)
	checkSameFetchItems(t, r, f, items)
}

func TestApplySuccessRollsBackOnStateUpdateError(t *testing.T) {
	r, c := openFetchRepo(t)
	f := createFetchFeed(t, r, Options{})
	g := settings.Global{DefaultRetention: 1, DefaultFetchIntervalMin: 15}
	applyFetch(t, r, f, g, 1, fetchEntry("x", "old"))
	id := checkTracked(t, r, f, "x")[0]
	seedFetchOutput(t, r, id, item.StatusFailed)
	before, items := readFetchState(t, r, f), readFetchItems(t, r, f)
	execFetchSQL(t, r, `CREATE TRIGGER reject_fetch_state BEFORE UPDATE ON feed_state
		BEGIN SELECT RAISE(ABORT, 'test fetch state update failure'); END`)
	c.Advance(time.Minute)
	got, err := r.ApplySuccess(t.Context(), f.ID, f.Source, []source.Entry{fetchEntry("y", "new")}, g)
	if err == nil || got != 0 {
		t.Fatalf("ApplySuccess() = (%d, %v), want zero jobs and an error", got, err)
	}

	checkFetchState(t, r, f, before)
	checkSameFetchItems(t, r, f, items)
	checkFetchChildren(t, r, id, 1, 1)
}

func fetchEntry(key, title string) source.Entry {
	return source.Entry{GUID: key, Item: item.Item{Title: title, Description: "description", Content: "content", Author: "author", PubDate: "2026-01-01T00:00:00Z"}}
}

func applyFetch(t *testing.T, r *Repo, f Feed, g settings.Global, want int, entries ...source.Entry) {
	t.Helper()
	got, err := r.ApplySuccess(t.Context(), f.ID, f.Source, entries, g)
	if err != nil || got != want {
		t.Fatalf("ApplySuccess() = (%d, %v), want (%d, nil)", got, err, want)
	}
}

func checkTracked(t *testing.T, r *Repo, f Feed, keys ...string) []string {
	t.Helper()
	rows, err := r.DB.Read.QueryContext(t.Context(), `SELECT id, dedup_key, position FROM tracked_items WHERE feed_id = ? ORDER BY position`, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id, key string
		var position int
		if err := rows.Scan(&id, &key, &position); err != nil {
			t.Fatal(err)
		}

		index := len(ids)
		if index >= len(keys) || key != "id:"+keys[index] || position != index {
			t.Fatalf("tracked row %d has key %q and position %d, want keys %v in order", index, key, position, keys)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if len(ids) != len(keys) {
		t.Fatalf("tracked count = %d, want %d for %v", len(ids), len(keys), keys)
	}

	return ids
}

func seedFetchOutput(t *testing.T, r *Repo, trackedID string, status item.Status) {
	t.Helper()
	now := r.Clock.Now().UnixMilli()
	execFetchSQL(t, r, `INSERT INTO output_items (id, tracked_item_id, status, item_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, r.NewID(), trackedID, status, `{"title":"old","categories":[]}`, now, now)
}

func checkFetchChildren(t *testing.T, r *Repo, trackedID string, wantJobs, wantOutputs int) {
	t.Helper()
	var jobs, outputs int
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT (SELECT COUNT(*) FROM jobs WHERE tracked_item_id = ?),
		(SELECT COUNT(*) FROM output_items WHERE tracked_item_id = ?)`, trackedID, trackedID).Scan(&jobs, &outputs)
	if err != nil || jobs != wantJobs || outputs != wantOutputs {
		t.Fatalf("child counts = (%d jobs, %d outputs, %v), want (%d jobs, %d outputs, nil)", jobs, outputs, err, wantJobs, wantOutputs)
	}
}

type fetchTestJob struct {
	id, input string
	created   int64
	claimed   sql.NullInt64
}

func readFetchJob(t *testing.T, r *Repo, trackedID string) fetchTestJob {
	t.Helper()
	var job fetchTestJob
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT id, input_json, created_at, claimed_at FROM jobs WHERE tracked_item_id = ?`, trackedID).
		Scan(&job.id, &job.input, &job.created, &job.claimed)
	if err != nil {
		t.Fatal(err)
	}

	return job
}

func checkNewFetchJob(t *testing.T, r *Repo, id string, want item.Item, now time.Time) {
	t.Helper()
	job := readFetchJob(t, r, id)
	var got item.Item
	if err := json.Unmarshal([]byte(job.input), &got); err != nil {
		t.Fatal(err)
	}

	want.Categories = []string{}
	if !reflect.DeepEqual(got, want) || job.created != now.UnixMilli() || job.claimed.Valid {
		t.Fatalf("new job = %+v, want input %+v created at %v and unclaimed", job, want, now)
	}
}

func readFetchState(t *testing.T, r *Repo, f Feed) State {
	t.Helper()
	got, err := r.Get(t.Context(), f.ID)
	if err != nil {
		t.Fatal(err)
	}

	return got.State
}

func checkFetchState(t *testing.T, r *Repo, f Feed, want State) {
	t.Helper()
	if got := readFetchState(t, r, f); !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		t.Fatalf("state = %s, want %s", gotJSON, wantJSON)
	}
}

func readFetchItems(t *testing.T, r *Repo, f Feed) []TrackedItem {
	t.Helper()
	got, err := r.Items(t.Context(), f.ID)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func checkSameFetchItems(t *testing.T, r *Repo, f Feed, want []TrackedItem) {
	t.Helper()
	if got := readFetchItems(t, r, f); !reflect.DeepEqual(got, want) {
		t.Fatalf("tracked items = %+v, want %+v", got, want)
	}
}

func checkNextFetch(t *testing.T, r *Repo, want time.Time, wantOK bool) {
	t.Helper()
	got, ok, err := r.NextFetchAt(t.Context())
	if err != nil || ok != wantOK || !got.Equal(want) {
		t.Fatalf("NextFetchAt() = (%v, %v, %v), want (%v, %v, nil)", got, ok, err, want, wantOK)
	}
}

func checkDueFeeds(t *testing.T, r *Repo, limit int, want ...Due) {
	t.Helper()
	got, err := r.DueFeeds(t.Context(), limit)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("DueFeeds(%d) = (%v, %v), want %v", limit, got, err, want)
	}
}

func openFetchRepo(t *testing.T) (*Repo, *clock.Fake) {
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
	c := clock.NewFake(time.Date(2026, time.January, 1, 0, 0, 0, 123000000, time.UTC))

	return &Repo{DB: db, Clock: c, NewID: ids.Sequence()}, c
}

func createFetchFeed(t *testing.T, r *Repo, opts Options) Feed {
	t.Helper()
	f, err := r.Create(t.Context(), Input{
		Name: "Test feed", Source: source.Source{Kind: source.KindRSSURL, Value: "https://example.com/feed"}, Options: opts,
	})
	if err != nil {
		t.Fatal(err)
	}

	return f
}

func execFetchSQL(t *testing.T, r *Repo, query string, args ...any) {
	t.Helper()
	if _, err := r.DB.Write.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}
