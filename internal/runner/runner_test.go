package runner_test

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/worker"
	"github.com/eternasuno/moon-feed/internal/worker/workertest"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const valid = `return {title="result", link="https://example.test", description="", items={}}`

type fetchFunc func(context.Context, model.Feed) (model.FeedData, error)

func (f fetchFunc) Fetch(ctx context.Context, feed model.Feed) (model.FeedData, error) {
	return f(ctx, feed)
}

func useFetchers(r *runner.Runner, feeds worker.FeedFetcher, pages worker.PageFetcher) {
	if feeds == nil {
		feeds = fetchFunc(func(context.Context, model.Feed) (model.FeedData, error) {
			return model.FeedData{}, errors.New("unexpected feed fetch")
		})
	}

	if pages == nil {
		pages = webFunc(func(context.Context, model.FetchRequest) (model.FetchResponse, error) {
			return model.FetchResponse{}, errors.New("unexpected page fetch")
		})
	}

	r.Engine = &worker.Client{Spawner: workertest.PipeSpawner{Deps: worker.ServeDeps{
		Clock: r.Clock,
		Fetchers: func(worker.Start) (worker.FeedFetcher, worker.PageFetcher) {
			return feeds, pages
		},
	}}}
}

func fixture(t *testing.T) (*runner.Runner, *clock.Fake, runner.Claim) {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	fake := clock.NewFake(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	newID := ids.Sequence()
	prefs, err := settings.Load(t.Context(), db, newID, "test")
	if err != nil {
		t.Fatal(err)
	}

	r := &runner.Runner{DB: db, Clock: fake, NewID: newID, Settings: prefs, Gate: runner.NewGate(2), RSSURL: "https://moon.test"}
	useFetchers(r, nil, nil)
	r.Cache = &cache.Store{DB: db, Clock: fake, NewID: newID}
	now := fake.Now().UnixMilli()
	cfg := prefs.Get()
	claim := runner.Claim{ScriptID: newID(), RunID: newID(), Code: valid, StartedAt: now,
		Limits: runner.Limits{Timeout: time.Duration(cfg.DefaultTimeoutSec) * time.Second, MemoryBytes: uint64(settings.MiB(cfg.DefaultMemoryMiB)), CacheBytes: settings.MiB(cfg.DefaultCacheMiB)}}
	if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO scripts
		(id, name, code, status, interval_min, created_at, updated_at) VALUES (?, ?, ?, 'active', ?, ?, ?)`,
		claim.ScriptID, "script", valid, 60, now, now); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO jobs
  (id, script_id, state, run_id, started_at) VALUES (?, ?, 'running', ?, ?)`, newID(), claim.ScriptID, claim.RunID, now); err != nil {
		t.Fatal(err)
	}

	return r, fake, claim
}

func claimJob(t *testing.T, r *runner.Runner, claim runner.Claim) {
	t.Helper()
	if _, err := r.DB.Write.ExecContext(t.Context(), `UPDATE jobs SET state = 'running', run_id = ?, started_at = ?, next_run_at = NULL WHERE script_id = ?`,
		claim.RunID, claim.StartedAt, claim.ScriptID); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, r *runner.Runner, claim runner.Claim) {
	t.Helper()
	if err := r.Run(t.Context(), claim); err != nil {
		t.Fatal(err)
	}
}

func output(t *testing.T, r *runner.Runner, id string) string {
	t.Helper()
	var xml, etag string
	if err := r.DB.Read.QueryRowContext(t.Context(), `SELECT xml, etag FROM outputs WHERE script_id = ?`, id).Scan(&xml, &etag); err != nil {
		t.Fatal(err)
	}

	before, stamped, _ := strings.Cut(xml, "<lastBuildDate>")
	_, after, found := strings.Cut(stamped, "</lastBuildDate>")
	if !found || etag != rss.ETag([]byte(before+after)) {
		t.Fatalf("incorrect output ETag %q", etag)
	}

	return xml
}

func state(t *testing.T, r *runner.Runner, id string) (status, reason, logs string, finished int64, next sql.NullInt64) {
	t.Helper()
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT runs.status, runs.error, runs.logs, runs.finished_at, jobs.next_run_at
  FROM jobs JOIN runs ON runs.script_id = jobs.script_id WHERE jobs.script_id = ? ORDER BY runs.started_at DESC, runs.id DESC LIMIT 1`, id).
		Scan(&status, &reason, &logs, &finished, &next)
	if err != nil {
		t.Fatal(err)
	}

	return status, reason, logs, finished, next
}

func seedCache(t *testing.T, r *runner.Runner, id, key string) {
	t.Helper()
	stored, err := r.Cache.Insert(t.Context(), id, r.NewID(), key, []byte(`"stored"`), settings.MiB(1))
	if err != nil || !stored {
		t.Fatalf("seed cache %s: stored=%v, err=%v", key, stored, err)
	}
}

func assertCache(t *testing.T, r *runner.Runner, id, key, want string) {
	t.Helper()
	data, found, err := r.Cache.LookupWithinLimit(t.Context(), id, key, math.MaxInt64)
	if err != nil || found != (want != "") || string(data) != want {
		t.Fatalf("cache %s = %q, found=%v, err=%v, want %q", key, data, found, err, want)
	}
}

func TestRunPublishesAndSweepsOnlyUntouchedCache(t *testing.T) {
	r, fake, claim := fixture(t)
	seedCache(t, r, claim.ScriptID, "keep")
	seedCache(t, r, claim.ScriptID, "sweep")
	claim.Feeds = []model.Feed{{Name: "unused"}}
	claim.Code = `local v = ctx.cache("keep", function() error("expected hit") end)
		ctx.log(v)
		ctx.cache("new", function() return false end)
		` + valid
	run(t, r, claim)

	xml := output(t, r, claim.ScriptID)
	if !strings.Contains(xml, r.RSSURL+"/rss/"+claim.ScriptID+".xml") || !strings.Contains(xml, "<title>result</title>") {
		t.Fatalf("unexpected RSS: %s", xml)
	}

	status, reason, logs, finished, next := state(t, r, claim.ScriptID)
	if status != "succeeded" || reason != "" || logs != `["stored"]` || finished != fake.Now().UnixMilli() || !next.Valid || next.Int64 != fake.Now().Add(time.Hour).UnixMilli() {
		t.Fatalf("status=%s error=%s logs=%s finish=%d next=%v", status, reason, logs, finished, next)
	}

	assertCache(t, r, claim.ScriptID, "keep", `"stored"`)
	assertCache(t, r, claim.ScriptID, "new", "false")
	assertCache(t, r, claim.ScriptID, "sweep", "")
}

func TestFailedRunKeepsOutputAndCacheWrites(t *testing.T) {
	r, _, claim := fixture(t)
	run(t, r, claim)
	previous := output(t, r, claim.ScriptID)
	seedCache(t, r, claim.ScriptID, "old")
	claim.RunID = r.NewID()
	claimJob(t, r, claim)
	started, stopped := make(chan struct{}), make(chan struct{})
	useFetchers(r, fetchFunc(func(ctx context.Context, feed model.Feed) (model.FeedData, error) {
		if feed.Name == "blocked" {
			close(started)
			<-ctx.Done()
			close(stopped)

			return model.FeedData{}, ctx.Err()
		}

		<-started

		return model.FeedData{}, errors.New("feed failing: upstream unavailable")
	}), nil)
	claim.Feeds = []model.Feed{{Name: "blocked"}, {Name: "failing"}}
	claim.Code = `ctx.cache("new", function() return 42 end); ctx.log("before"); ctx.feeds(); ` + strings.Replace(valid, `"result"`, `"replacement"`, 1)
	run(t, r, claim)
	<-stopped

	status, reason, logs, _, _ := state(t, r, claim.ScriptID)
	if status != "failed" || !strings.Contains(reason, "feed failing: upstream unavailable") || logs != `["before"]` {
		t.Fatalf("status=%s error=%s logs=%s", status, reason, logs)
	}

	if got := output(t, r, claim.ScriptID); got != previous {
		t.Fatalf("output changed to %s", got)
	}

	assertCache(t, r, claim.ScriptID, "old", `"stored"`)
	assertCache(t, r, claim.ScriptID, "new", "42")
}

func TestRunSQLiteTooBigKeepsPreviousOutputAndReschedules(t *testing.T) {
	r, fake, claim := fixture(t)
	run(t, r, claim)
	previous := output(t, r, claim.ScriptID)
	seedCache(t, r, claim.ScriptID, "old")
	lastSuccess := fake.Now().UnixMilli()
	fake.Advance(time.Minute)
	claim.RunID, claim.StartedAt = r.NewID(), fake.Now().UnixMilli()
	claim.Code = `ctx.log("before publish"); return {title="replacement", link="", description=string.rep("x", 2048), items={}}`
	claimJob(t, r, claim)

	// The writer has one connection. Return it to the pool with the lower limit.
	conn, err := r.DB.Write.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, limitErr := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, 1024)
	if closeErr := conn.Close(); limitErr != nil || closeErr != nil {
		t.Fatalf("set SQLite length limit: %v, close connection: %v", limitErr, closeErr)
	}

	run(t, r, claim)
	status, reason, logs, finished, next := state(t, r, claim.ScriptID)
	if status != "failed" || reason != "rendered RSS is too large to store" || logs != `["before publish"]` || !next.Valid || next.Int64 != finished+time.Hour.Milliseconds() {
		t.Fatalf("status=%q error=%q logs=%s finished=%d next=%v", status, reason, logs, finished, next)
	}

	var job string
	var success int64
	err = r.DB.Read.QueryRowContext(t.Context(), `SELECT state, last_success_at FROM jobs WHERE script_id = ?`, claim.ScriptID).Scan(&job, &success)
	if err != nil || job != "idle" || success != lastSuccess {
		t.Fatalf("job=%q last success=%d, want idle at %d, error=%v", job, success, lastSuccess, err)
	}

	if got := output(t, r, claim.ScriptID); got != previous {
		t.Fatalf("output changed to %s", got)
	}

	assertCache(t, r, claim.ScriptID, "old", `"stored"`)
}

func TestRunWithUnchangedContentKeepsOutputAndSweepsCache(t *testing.T) {
	r, fake, claim := fixture(t)
	useFetchers(r, nil, webFunc(func(context.Context, model.FetchRequest) (model.FetchResponse, error) {
		fake.Advance(time.Minute)

		return model.FetchResponse{}, nil
	}))
	claim.Code = `ctx.http.fetch("https://example.test/"); ` + valid
	run(t, r, claim)
	first := output(t, r, claim.ScriptID)
	if !strings.Contains(first, "<lastBuildDate>Thu, 01 Jan 2026 10:01:00 +0000</lastBuildDate>") {
		t.Fatalf("output does not carry the finish time: %s", first)
	}

	seedCache(t, r, claim.ScriptID, "old")
	claim.RunID, claim.StartedAt = r.NewID(), fake.Now().UnixMilli()
	claimJob(t, r, claim)
	run(t, r, claim)

	status, reason, _, finished, _ := state(t, r, claim.ScriptID)
	if status != "succeeded" || finished != claim.StartedAt+time.Minute.Milliseconds() {
		t.Fatalf("status=%s error=%s finish=%d", status, reason, finished)
	}

	if got := output(t, r, claim.ScriptID); got != first {
		t.Fatalf("unchanged content replaced output: %s", got)
	}

	assertCache(t, r, claim.ScriptID, "old", "")
}

func TestRunWithoutSelfLinkFailsAndKeepsOutput(t *testing.T) {
	r, fake, claim := fixture(t)
	run(t, r, claim)
	previous := output(t, r, claim.ScriptID)
	fake.Advance(time.Minute)
	claim.RunID, claim.StartedAt = r.NewID(), fake.Now().UnixMilli()
	claimJob(t, r, claim)
	r.Engine = engineFunc(func(context.Context, worker.ParentHost, worker.Start) worker.Result {
		return worker.Result{XML: []byte("<rss/>")}
	})
	run(t, r, claim)

	if status, reason, _, _, _ := state(t, r, claim.ScriptID); status != "failed" || reason != rss.ErrNotRendered.Error() {
		t.Fatalf("status=%s error=%s", status, reason)
	}

	if got := output(t, r, claim.ScriptID); got != previous {
		t.Fatalf("output changed to %s", got)
	}
}

func TestRunBoundsCombinedFeedData(t *testing.T) {
	for _, tc := range []struct {
		memoryMiB int
		status    string
	}{
		{1, "failed"},
		{2, "succeeded"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			r, _, claim := fixture(t)
			claim.Limits.MemoryBytes = uint64(settings.MiB(tc.memoryMiB))
			claim.Feeds = []model.Feed{{ID: "first"}, {ID: "second"}}
			claim.Code = `assert(#ctx.feeds() == 2); ` + valid
			text := strings.Repeat("é", 300*1024)
			useFetchers(r, fetchFunc(func(_ context.Context, feed model.Feed) (model.FeedData, error) {
				return model.FeedData{ID: feed.ID, Items: []model.Item{{Content: &text}}}, nil
			}), nil)

			run(t, r, claim)
			status, reason, _, _, _ := state(t, r, claim.ScriptID)
			if status != tc.status || (tc.status == "failed" && !strings.Contains(reason, "feed data exceeds the memory limit (1 MiB)")) {
				t.Fatalf("status=%q, error=%q, want %s", status, reason, tc.status)
			}
		})
	}
}

func TestRunBoundsCacheHitByClaimMemory(t *testing.T) {
	r, _, claim := fixture(t)
	data := []byte(`"` + strings.Repeat("x", 1024*1024) + `"`)
	stored, err := r.Cache.Insert(t.Context(), claim.ScriptID, r.NewID(), "cached", data, int64(len(data)))
	if err != nil || !stored {
		t.Fatalf("seed cache: stored=%v, err=%v", stored, err)
	}

	claim.Code = `local value = ctx.cache("cached", function() error("cache miss") end); assert(#value == 1024 * 1024); ` + valid
	claim.Limits.MemoryBytes = uint64(settings.MiB(1))
	run(t, r, claim)
	status, reason, _, _, _ := state(t, r, claim.ScriptID)
	if status != "failed" || !strings.Contains(reason, "cache entry for key exceeds the memory limit (1 MiB)") {
		t.Fatalf("status=%q error=%q", status, reason)
	}

	claim.RunID = r.NewID()
	claim.Limits.MemoryBytes = uint64(settings.MiB(2))
	claimJob(t, r, claim)
	run(t, r, claim)
	status, reason, _, _, _ = state(t, r, claim.ScriptID)
	if status != "succeeded" {
		t.Fatalf("status=%q error=%q", status, reason)
	}
}

func TestOutputValidationPreservesFieldPath(t *testing.T) {
	r, _, claim := fixture(t)
	cfg := r.Settings.Get()
	cfg.BrowserlessToken = "title"
	if err := r.Settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	claim.Code = `return {link="",description="",items={}}`
	const want = "title: missing"
	t.Run("scheduled", func(t *testing.T) {
		run(t, r, claim)
		status, reason, _, _, _ := state(t, r, claim.ScriptID)
		if status != "failed" || reason != want {
			t.Fatalf("status=%s error=%q, want failed and %q", status, reason, want)
		}
	})
	t.Run("trial", func(t *testing.T) {
		res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, Code: claim.Code})
		if err != nil {
			t.Fatal(err)
		}

		if res.OK || res.Error != want {
			t.Fatalf("trial OK=%t error=%q, want false and %q", res.OK, res.Error, want)
		}
	})
}

func TestRunAppliesClaimMemoryLimit(t *testing.T) {
	r, _, claim := fixture(t)
	claim.Limits.MemoryBytes = uint64(settings.MiB(settings.MinMemoryMiB))
	claim.Code = `local large = string.rep("x", 20 * 1024 * 1024); ctx.log(#large); ` + valid
	run(t, r, claim)
	status, reason, _, _, _ := state(t, r, claim.ScriptID)
	if status != "failed" || !strings.Contains(reason, "memory limit exceeded") {
		t.Fatalf("status=%s error=%s", status, reason)
	}
}
