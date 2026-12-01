package feed

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
)

func TestFetchSchedule(t *testing.T) {
	r, c := openRepoTest(t)
	checkNextFetch(t, r, time.Time{}, false)
	now := c.Now()
	first := createFetchFeed(t, r, Options{})
	c.Advance(time.Minute)
	second := createFetchFeed(t, r, Options{})
	c.Advance(time.Minute)
	future := createFetchFeed(t, r, Options{})
	futureAt := c.Now().Add(time.Minute)
	execRepoTestSQL(t, r, `UPDATE feed_state SET next_fetch_at = ? WHERE feed_id = ?`, futureAt.UnixMilli(), future.ID)
	checkNextFetch(t, r, now, true)
	checkDueFeeds(t, r, 1, first.ID)
	checkDueFeeds(t, r, 10, first.ID, second.ID)
	c.Advance(time.Minute)
	checkDueFeeds(t, r, 10, first.ID, second.ID, future.ID)
}

func TestApplyDueSuccessReconcilesTrackedItems(t *testing.T) {
	r, c := openRepoTest(t)
	f := createFetchFeed(t, r, Options{})
	execRepoTestSQL(t, r, `UPDATE settings SET value_json = ?`, `{"global":{"default_retention":3,"default_fetch_interval_min":15}}`)
	applyFetch(t, r, f, 2, fetchEntry("outside"), fetchEntry("b"))
	before := checkTracked(t, r, f, "outside", "b")
	seedFetchOutput(t, r, before[0], item.StatusFailed)
	execRepoTestSQL(t, r, `UPDATE jobs SET claimed_at = ? WHERE tracked_item_id = ?`, c.Now().UnixMilli(), before[1])
	job := readRepoTestJob(t, r, before[1])
	c.Advance(time.Minute)
	target := Due{FeedID: f.ID, Source: f.Source, NextFetchAt: readFetchState(t, r, f).NextFetchAt}
	if err := r.ApplyDueFailure(t.Context(), target, "upstream error"); err != nil {
		t.Fatal(err)
	}

	c.Advance(time.Minute)
	applyFetch(t, r, f, 2, fetchEntry("a"), fetchEntry("b"),
		fetchEntry("b"), fetchEntry("c"), fetchEntry("d"))
	current := checkTracked(t, r, f, "a", "b", "c")
	if current[1] != before[1] || readRepoTestJob(t, r, current[1]) != job {
		t.Fatal("retained item or its existing job changed")
	}

	checkFetchChildren(t, r, before[0], 0, 0)
	now := c.Now()
	checkFetchState(t, r, f, State{
		LastFetchAt: new(now.UnixMilli()), LastSuccessAt: new(now.UnixMilli()),
		NextFetchAt: now.Add(15 * time.Minute).UnixMilli(),
	})
	applyFetch(t, r, f, 1, fetchEntry("outside"))
	if returned := checkTracked(t, r, f, "outside"); returned[0] == before[0] {
		t.Fatal("re-entering item reused its old tracked ID")
	}
}

func TestApplyDueSuccessDispatch(t *testing.T) {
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
			r, c := openRepoTest(t)
			f := createFetchFeed(t, r, Options{})
			applyFetch(t, r, f, 1, fetchEntry("x"))
			id := checkTracked(t, r, f, "x")[0]
			execRepoTestSQL(t, r, `DELETE FROM jobs WHERE tracked_item_id = ?`, id)
			outputs := 0
			if tc.status != "" {
				seedFetchOutput(t, r, id, tc.status)
				outputs++
			}

			c.Advance(time.Minute)
			upstream := fetchEntry("x").Item
			upstream.PubDate = "2026-01-02T00:00:00Z"
			entry := source.NewEntry(upstream)
			applyFetch(t, r, f, tc.jobs, entry)
			checkFetchChildren(t, r, id, tc.jobs, outputs)
			if tc.jobs == 1 {
				checkNewFetchJob(t, r, id, entry.Item, c.Now())
			}
		})
	}
}

func TestApplyDueSuccessUsesCurrentRetention(t *testing.T) {
	r, _ := openRepoTest(t)
	f := createFetchFeed(t, r, Options{})
	execRepoTestSQL(t, r, `UPDATE settings SET value_json = ?`, `{"global":{"default_retention":3,"default_fetch_interval_min":15}}`)
	entries := []source.Entry{fetchEntry("a"), fetchEntry("b"), fetchEntry("c")}
	applyFetch(t, r, f, 3, entries...)
	checkTracked(t, r, f, "a", "b", "c")
	execRepoTestSQL(t, r, `UPDATE settings SET value_json = ?`, `{"global":{"default_retention":1,"default_fetch_interval_min":15}}`)
	applyFetch(t, r, f, 0, entries...)
	checkTracked(t, r, f, "a")
	execRepoTestSQL(t, r, `UPDATE feeds SET options_json = ? WHERE id = ?`, `{"max_items":2}`, f.ID)
	applyFetch(t, r, f, 1, entries...)
	checkTracked(t, r, f, "a", "b")
}

func TestApplyDueFailure(t *testing.T) {
	r, c := openRepoTest(t)
	f := createFetchFeed(t, r, Options{})
	applyFetch(t, r, f, 1, fetchEntry("x"))
	successAt := c.Now().UnixMilli()
	id := checkTracked(t, r, f, "x")[0]
	seedFetchOutput(t, r, id, item.StatusFailed)
	before := readFetchItems(t, r, f)
	job := readRepoTestJob(t, r, id)
	execRepoTestSQL(t, r, `UPDATE feeds SET options_json = ? WHERE id = ?`, `{"fetch_interval_min":30}`, f.ID)
	c.Advance(time.Minute)
	target := Due{FeedID: f.ID, Source: f.Source, NextFetchAt: readFetchState(t, r, f).NextFetchAt}
	if err := r.ApplyDueFailure(t.Context(), target, "upstream error"); err != nil {
		t.Fatal(err)
	}

	now := c.Now()
	checkFetchState(t, r, f, State{
		LastFetchAt: new(now.UnixMilli()), LastSuccessAt: &successAt, LastError: new("upstream error"),
		NextFetchAt: now.Add(30 * time.Minute).UnixMilli(),
	})
	checkSameFetchItems(t, r, f, before)
	if readRepoTestJob(t, r, id) != job {
		t.Fatal("failed fetch changed the existing job")
	}
}

func TestFetchIgnoresChangedSource(t *testing.T) {
	for _, change := range []source.Source{
		{Kind: source.KindRSSURL, Value: "https://example.com/new"},
		{Kind: "script", Value: "https://example.com/feed"},
	} {
		t.Run(change.Kind, func(t *testing.T) {
			r, c := openRepoTest(t)
			f := createFetchFeed(t, r, Options{})
			applyFetch(t, r, f, 1, fetchEntry("x"))
			target := Due{FeedID: f.ID, Source: f.Source, NextFetchAt: readFetchState(t, r, f).NextFetchAt}
			execRepoTestSQL(t, r, `UPDATE feed_sources SET kind = ?, value = ? WHERE feed_id = ?`, change.Kind, change.Value, f.ID)
			before, items := readFetchState(t, r, f), readFetchItems(t, r, f)
			c.Advance(time.Minute)
			if got, err := r.ApplyDueSuccess(t.Context(), target, []source.Entry{fetchEntry("y")}); err != nil || got != 0 {
				t.Fatalf("ApplyDueSuccess() = (%d, %v), want (0, nil)", got, err)
			}

			checkFetchState(t, r, f, before)
			checkSameFetchItems(t, r, f, items)
			if err := r.ApplyDueFailure(t.Context(), target, "stale error"); err != nil {
				t.Fatal(err)
			}

			checkFetchState(t, r, f, before)
			checkSameFetchItems(t, r, f, items)
		})
	}
}

func TestFetchIgnoresDeletedFeed(t *testing.T) {
	r, _ := openRepoTest(t)
	f := createFetchFeed(t, r, Options{})
	target := Due{FeedID: f.ID, Source: f.Source, NextFetchAt: f.State.NextFetchAt}
	if err := r.Delete(t.Context(), f.ID); err != nil {
		t.Fatal(err)
	}

	if got, err := r.ApplyDueSuccess(t.Context(), target, []source.Entry{fetchEntry("x")}); err != nil || got != 0 {
		t.Fatalf("ApplyDueSuccess() = (%d, %v), want (0, nil)", got, err)
	}

	if err := r.ApplyDueFailure(t.Context(), target, "stale error"); err != nil {
		t.Fatal(err)
	}

	checkNextFetch(t, r, time.Time{}, false)
}

func TestApplyDueSuccessCanceled(t *testing.T) {
	r, c := openRepoTest(t)
	f := createFetchFeed(t, r, Options{})
	applyFetch(t, r, f, 1, fetchEntry("x"))
	before, items := readFetchState(t, r, f), readFetchItems(t, r, f)
	c.Advance(time.Minute)
	target := Due{FeedID: f.ID, Source: f.Source, NextFetchAt: before.NextFetchAt}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := r.ApplyDueSuccess(ctx, target, []source.Entry{fetchEntry("y")})
	if !errors.Is(err, context.Canceled) || got != 0 {
		t.Fatalf("canceled ApplyDueSuccess() = (%d, %v), want (0, context.Canceled)", got, err)
	}

	checkFetchState(t, r, f, before)
	checkSameFetchItems(t, r, f, items)
}

func TestApplyDueSuccessRollsBackOnStateUpdateError(t *testing.T) {
	r, c := openRepoTest(t)
	f := createFetchFeed(t, r, Options{})
	applyFetch(t, r, f, 1, fetchEntry("x"))
	id := checkTracked(t, r, f, "x")[0]
	seedFetchOutput(t, r, id, item.StatusFailed)
	before, items := readFetchState(t, r, f), readFetchItems(t, r, f)
	execRepoTestSQL(t, r, `CREATE TRIGGER reject_fetch_state BEFORE UPDATE ON feed_state
		BEGIN SELECT RAISE(ABORT, 'test fetch state update failure'); END`)
	c.Advance(time.Minute)
	target := Due{FeedID: f.ID, Source: f.Source, NextFetchAt: before.NextFetchAt}
	got, err := r.ApplyDueSuccess(t.Context(), target, []source.Entry{fetchEntry("y")})
	if err == nil || got != 0 {
		t.Fatalf("ApplyDueSuccess() = (%d, %v), want zero jobs and an error", got, err)
	}

	checkFetchState(t, r, f, before)
	checkSameFetchItems(t, r, f, items)
	checkFetchChildren(t, r, id, 1, 1)
}

func fetchEntry(title string) source.Entry {
	return source.NewEntry(item.Item{Title: title, Description: "description", Content: "content", Author: "author", PubDate: "2026-01-01T00:00:00Z"})
}

func applyFetch(t *testing.T, r *Repo, f Feed, want int, entries ...source.Entry) {
	t.Helper()
	target := Due{FeedID: f.ID, Source: f.Source, NextFetchAt: readFetchState(t, r, f).NextFetchAt}
	got, err := r.ApplyDueSuccess(t.Context(), target, entries)
	if err != nil || got != want {
		t.Fatalf("ApplyDueSuccess() = (%d, %v), want (%d, nil)", got, err, want)
	}
}

func checkTracked(t *testing.T, r *Repo, f Feed, titles ...string) []string {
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
		if index >= len(titles) || key != fetchEntry(titles[index]).Key || position != index {
			t.Fatalf("tracked row %d has key %q and position %d, want entries %v in order", index, key, position, titles)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if len(ids) != len(titles) {
		t.Fatalf("tracked count = %d, want %d for %v", len(ids), len(titles), titles)
	}

	return ids
}

func seedFetchOutput(t *testing.T, r *Repo, trackedID string, status item.Status) {
	t.Helper()
	now := r.Clock.Now().UnixMilli()
	execRepoTestSQL(t, r, `INSERT INTO output_items (id, tracked_item_id, status, item_json, created_at, updated_at)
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

func checkNewFetchJob(t *testing.T, r *Repo, id string, want item.Item, now time.Time) {
	t.Helper()
	job := readRepoTestJob(t, r, id)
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

func checkDueFeeds(t *testing.T, r *Repo, limit int, want ...string) {
	t.Helper()
	got, err := r.DueFeeds(t.Context(), limit)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("DueFeeds(%d) = (%v, %v), want %v", limit, got, err, want)
	}
}

func createFetchFeed(t *testing.T, r *Repo, opts Options) Feed {
	t.Helper()
	if _, err := settings.Load(t.Context(), r.DB, r.Clock, r.NewID, "test"); err != nil {
		t.Fatal(err)
	}

	f, err := r.Create(t.Context(), Input{
		Name: "Test feed", Source: source.Source{Kind: source.KindRSSURL, Value: "https://example.com/feed"}, Options: opts,
	})
	if err != nil {
		t.Fatal(err)
	}

	return f
}
