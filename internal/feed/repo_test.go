package feed

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
)

func openRepoTest(t *testing.T) (*Repo, *clock.Fake) {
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
	c := clock.NewFake(time.UnixMilli(1_800_000_000_000))

	return &Repo{DB: db, Clock: c, NewID: ids.Sequence()}, c
}

func createRepoTestFeed(t *testing.T, r *Repo, in Input) Feed {
	t.Helper()
	f, err := r.Create(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}

	return f
}

func execRepoTestSQL(t *testing.T, r *Repo, query string, args ...any) {
	t.Helper()
	if _, err := r.DB.Write.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func checkRepoTestCounts(t *testing.T, r *Repo, query string, want ...int) {
	t.Helper()
	counts := make([]int, len(want))
	dest := make([]any, len(want))
	for i := range counts {
		dest[i] = &counts[i]
	}

	if err := r.DB.Read.QueryRowContext(t.Context(), query).Scan(dest...); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(counts, want) {
		t.Errorf("row counts = %v, want %v", counts, want)
	}
}

func TestRepoCreateFeed(t *testing.T) {
	r, c := openRepoTest(t)
	in := repoTestInput()
	in.Name = "  Feed with options  "
	in.Options = Options{FetchIntervalMin: new(30), MaxItems: new(8)}
	in.Channel = source.Channel{Title: "Channel", Link: "https://example.com/"}
	created := createRepoTestFeed(t, r, in)

	now := clock.Millis(c.Now())
	in.Name = "Feed with options"
	want := Feed{ID: created.ID, Input: in, State: State{NextFetchAt: now}, CreatedAt: now, UpdatedAt: now}
	if created.ID == "" || !reflect.DeepEqual(created, want) {
		t.Fatalf("Create = %+v, want %+v with a nonempty ID", created, want)
	}

	checkRepoTestCounts(t, r, `SELECT (SELECT COUNT(*) FROM feeds),
		(SELECT COUNT(*) FROM feed_sources), (SELECT COUNT(*) FROM feed_state)`, 1, 1, 1)
	got, err := r.Get(t.Context(), created.ID)
	if err != nil || !reflect.DeepEqual(got, created) {
		t.Errorf("Get = %+v, %v, want %+v", got, err, created)
	}
}

func seedRepoTestItems(t *testing.T, r *Repo, id string) (first, second string) {
	t.Helper()
	second, first = r.NewID(), r.NewID()
	execRepoTestSQL(t, r, `INSERT INTO tracked_items (id, feed_id, dedup_key, position)
		VALUES (?, ?, ?, ?), (?, ?, ?, ?)`, second, id, "id:second", 1, first, id, "id:first", 0)
	execRepoTestSQL(t, r, `INSERT INTO jobs (id, tracked_item_id, input_json, created_at)
		VALUES (?, ?, ?, ?)`, r.NewID(), second, `{"title":"second"}`, 10)
	execRepoTestSQL(t, r, `INSERT INTO output_items (id, tracked_item_id, status, item_json, error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, r.NewID(), first, item.StatusFailed,
		`{"title":"first","categories":["news"]}`, "script failed", 20, 30)

	return first, second
}

func TestRepoFeedViews(t *testing.T) {
	r, c := openRepoTest(t)
	first := createRepoTestFeed(t, r, repoTestInput())
	seedRepoTestItems(t, r, first.ID)
	seedRepoTestClaimedJob(t, r, first.ID)
	second := createRepoTestFeed(t, r, repoTestInput())
	c.Advance(time.Minute)
	first.CreatedAt = clock.Millis(c.Now())
	execRepoTestSQL(t, r, `UPDATE feeds SET created_at = ? WHERE id = ?`, first.CreatedAt, first.ID)

	execRepoTestSQL(t, r, `UPDATE feed_state SET last_fetch_at = ?, last_success_at = ?, last_error = ?
		WHERE feed_id = ?`, 200, 100, "upstream failed", first.ID)
	first.State.LastFetchAt = new(int64(200))
	first.State.LastSuccessAt = new(int64(100))
	first.State.LastError = new("upstream failed")
	first.HasFailed = true
	first.Processing = 2

	got, err := r.Get(t.Context(), first.ID)
	if err != nil || !reflect.DeepEqual(got, first) {
		t.Errorf("Get = %+v, %v, want %+v", got, err, first)
	}

	list, err := r.List(t.Context())
	want := []Feed{second, first}
	if err != nil || !reflect.DeepEqual(list, want) {
		t.Errorf("List = %+v, %v, want %+v", list, err, want)
	}
}

func seedRepoTestClaimedJob(t *testing.T, r *Repo, id string) {
	t.Helper()
	trackedID := r.NewID()
	execRepoTestSQL(t, r, `INSERT INTO tracked_items (id, feed_id, dedup_key, position) VALUES (?, ?, ?, ?)`,
		trackedID, id, "id:third", 2)
	execRepoTestSQL(t, r, `INSERT INTO jobs (id, tracked_item_id, input_json, claimed_at, created_at)
		VALUES (?, ?, ?, ?, ?)`, r.NewID(), trackedID, `{}`, 20, 10)
}

func TestRepoUpdateChannelAndSource(t *testing.T) {
	r, c := openRepoTest(t)
	created := createRepoTestFeed(t, r, repoTestInput())
	c.Advance(time.Minute)
	in := created.Input
	in.Channel = source.Channel{Title: "Edited channel", Link: "https://example.com/"}
	updated, err := r.Update(t.Context(), created.ID, in, repoTestSettings())
	if err != nil || updated.Source != created.Source || updated.Channel != in.Channel ||
		updated.State.NextFetchAt != created.State.NextFetchAt || updated.UpdatedAt != clock.Millis(c.Now()) {
		t.Fatalf("channel update = %+v, %v", updated, err)
	}

	// A source-only edit must preserve the stored channel, including existing JSON fields.
	channelJSON := `{ "title": "Edited channel", "link": "https://example.com/", "extra": true }`
	execRepoTestSQL(t, r, `UPDATE feeds SET channel_json = ? WHERE id = ?`, channelJSON, created.ID)
	c.Advance(time.Minute)
	in.Source.Value = "https://example.com/new-feed"
	in.Options.FetchIntervalMin = new(30)
	execRepoTestSQL(t, r, `UPDATE feed_state SET last_fetch_at = ? WHERE feed_id = ?`, created.CreatedAt, created.ID)
	updated, err = r.Update(t.Context(), created.ID, in, repoTestSettings())
	if err != nil || updated.Source != in.Source || updated.Channel != in.Channel ||
		updated.State.NextFetchAt != clock.Millis(c.Now()) || updated.CreatedAt != created.CreatedAt {
		t.Fatalf("source update = %+v, %v", updated, err)
	}

	var stored string
	if err := r.DB.Read.QueryRowContext(t.Context(), `SELECT channel_json FROM feeds WHERE id = ?`, created.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}

	if stored != channelJSON {
		t.Errorf("stored channel after source update = %q, want %q", stored, channelJSON)
	}

	got, err := r.Get(t.Context(), created.ID)
	if err != nil || !reflect.DeepEqual(got, updated) {
		t.Errorf("Get after update = %+v, %v, want %+v", got, err, updated)
	}
}

func TestRepoUpdateInterval(t *testing.T) {
	for _, tc := range []struct {
		name      string
		minutes   int
		lastFetch bool
		next      time.Duration
	}{
		{name: "last fetch plus new interval", minutes: 30, lastFetch: true, next: 30 * time.Minute},
		{name: "overdue fetch becomes due now", minutes: 15, lastFetch: true, next: 20 * time.Minute},
		{name: "never fetched keeps schedule", minutes: 30, next: 2 * time.Hour},
		{name: "explicit default keeps schedule", minutes: 60, lastFetch: true, next: 2 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, c := openRepoTest(t)
			r.Jitter = func(time.Duration) time.Duration {
				t.Fatal("editing a feed must not apply jitter")

				return 0
			}
			f := createRepoTestFeed(t, r, repoTestInput())
			var lastFetch *int64
			if tc.lastFetch {
				lastFetch = &f.CreatedAt
			}

			execRepoTestSQL(t, r, `UPDATE feed_state SET last_fetch_at = ?, next_fetch_at = ? WHERE feed_id = ?`,
				lastFetch, f.CreatedAt+(2*time.Hour).Milliseconds(), f.ID)
			c.Advance(20 * time.Minute)
			in := f.Input
			in.Options.FetchIntervalMin = &tc.minutes
			updated, err := r.Update(t.Context(), f.ID, in, repoTestSettings())
			want := f.CreatedAt + tc.next.Milliseconds()
			if err != nil || updated.State.NextFetchAt != want {
				t.Fatalf("Update next_fetch_at = %d, %v, want %d", updated.State.NextFetchAt, err, want)
			}

			got, err := r.Get(t.Context(), f.ID)
			if err != nil || got.State.NextFetchAt != want {
				t.Errorf("stored next_fetch_at = %d, %v, want %d", got.State.NextFetchAt, err, want)
			}
		})
	}
}

func TestRepoMissingFeed(t *testing.T) {
	r, _ := openRepoTest(t)
	ctx := t.Context()
	id := "missing"
	_, getErr := r.Get(ctx, id)
	_, updateErr := r.Update(ctx, id, repoTestInput(), repoTestSettings())
	_, itemsErr := r.Items(ctx, id)
	_, processorErr := r.Processor(ctx, id)
	for operation, err := range map[string]error{
		"Get": getErr, "Update": updateErr, "Items": itemsErr, "Processor": processorErr,
		"SaveProcessor empty": r.SaveProcessor(ctx, id, ""), "SaveProcessor code": r.SaveProcessor(ctx, id, "code"),
	} {
		if !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("%s error = %v, want ErrNotFound", operation, err)
		}
	}
}

func TestRepoDeleteCascades(t *testing.T) {
	r, _ := openRepoTest(t)
	id := createRepoTestFeed(t, r, repoTestInput()).ID
	seedRepoTestItems(t, r, id)
	if err := r.SaveProcessor(t.Context(), id, "code"); err != nil {
		t.Fatal(err)
	}

	if err := r.Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}

	checkRepoTestCounts(t, r, `SELECT (SELECT COUNT(*) FROM feeds), (SELECT COUNT(*) FROM feed_sources),
		(SELECT COUNT(*) FROM feed_state), (SELECT COUNT(*) FROM feed_processors),
		(SELECT COUNT(*) FROM tracked_items), (SELECT COUNT(*) FROM jobs), (SELECT COUNT(*) FROM output_items)`,
		0, 0, 0, 0, 0, 0, 0)
	if err := r.Delete(t.Context(), id); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("second Delete = %v, want ErrNotFound", err)
	}
}

func TestRepoItems(t *testing.T) {
	r, _ := openRepoTest(t)
	id := createRepoTestFeed(t, r, repoTestInput()).ID
	items, err := r.Items(t.Context(), id)
	if err != nil || len(items) != 0 {
		t.Fatalf("Items before tracking = %+v, %v, want empty list", items, err)
	}

	first, second := seedRepoTestItems(t, r, id)
	items, err = r.Items(t.Context(), id)
	if err != nil || len(items) != 2 {
		t.Fatalf("Items = %+v, %v, want two items", items, err)
	}

	if items[0].ID != first || items[0].Position != 0 || items[0].Processing || items[0].Output == nil {
		t.Fatalf("first item = %+v, want failed output and no job", items[0])
	}

	output := items[0].Output
	want := Output{ID: output.ID, Status: item.StatusFailed, Error: new("script failed"),
		Item: item.Item{Title: "first", Categories: []string{"news"}}, CreatedAt: 20, UpdatedAt: 30}
	if output.ID == "" || !reflect.DeepEqual(*output, want) {
		t.Errorf("output = %+v, want %+v with a nonempty ID", output, want)
	}

	if want := (TrackedItem{ID: second, Position: 1, Processing: true}); items[1] != want {
		t.Errorf("second item = %+v, want %+v", items[1], want)
	}
}

func TestRepoSaveProcessor(t *testing.T) {
	r, c := openRepoTest(t)
	id := createRepoTestFeed(t, r, repoTestInput()).ID
	_, tracked := seedRepoTestItems(t, r, id)
	ctx := t.Context()
	if code, err := r.Processor(ctx, id); err != nil || code != "" {
		t.Fatalf("Processor before save = %q, %v", code, err)
	}

	calls := 0
	nextID := r.NewID
	r.NewID = func() string {
		calls++

		return nextID()
	}
	execRepoTestSQL(t, r, `UPDATE jobs SET claimed_at = ? WHERE tracked_item_id = ?`, clock.Millis(c.Now()), tracked)
	job := readRepoTestJob(t, r, tracked)
	if err := r.SaveProcessor(ctx, id, "first code"); err != nil {
		t.Fatal(err)
	}

	originalID, _ := readRepoTestProcessor(t, r, id)
	c.Advance(time.Second)
	if err := r.SaveProcessor(ctx, id, "second code"); err != nil {
		t.Fatal(err)
	}

	updatedID, updatedAt := readRepoTestProcessor(t, r, id)
	if calls != 1 || originalID == "" || originalID != updatedID || updatedAt != clock.Millis(c.Now()) {
		t.Errorf("processor upsert id = %q (original %q), updated at = %d, ID calls = %d", updatedID, originalID, updatedAt, calls)
	}

	if code, err := r.Processor(ctx, id); err != nil || code != "second code" {
		t.Errorf("Processor after update = %q, %v", code, err)
	}

	if got := readRepoTestJob(t, r, tracked); got != job {
		t.Errorf("job after upsert = %+v, want %+v", got, job)
	}

	if err := r.SaveProcessor(ctx, id, ""); err != nil {
		t.Fatal(err)
	}

	checkRepoTestCounts(t, r, `SELECT (SELECT COUNT(*) FROM feed_processors), (SELECT COUNT(*) FROM jobs)`, 0, 1)
	if got := readRepoTestJob(t, r, tracked); got != job {
		t.Errorf("job after delete = %+v, want %+v", got, job)
	}

	if calls != 1 {
		t.Errorf("ID calls after delete = %d, want 1", calls)
	}
}

func readRepoTestProcessor(t *testing.T, r *Repo, id string) (string, int64) {
	t.Helper()
	var processorID string
	var updatedAt int64
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT id, updated_at FROM feed_processors WHERE feed_id = ?`, id).
		Scan(&processorID, &updatedAt)
	if err != nil {
		t.Fatal(err)
	}

	return processorID, updatedAt
}

type repoTestJob struct {
	id, input string
	claimed   sql.NullInt64
	created   int64
}

func readRepoTestJob(t *testing.T, r *Repo, tracked string) repoTestJob {
	t.Helper()
	var job repoTestJob
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT id, input_json, claimed_at, created_at FROM jobs WHERE tracked_item_id = ?`, tracked).
		Scan(&job.id, &job.input, &job.claimed, &job.created)
	if err != nil {
		t.Fatal(err)
	}

	return job
}
