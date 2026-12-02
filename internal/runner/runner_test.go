package runner_test

import (
	"context"
	"errors"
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
)

const valid = `return {title="result", link="https://example.test", description="", items={}}`

type fetchFunc func(context.Context, model.Subscription) (model.Feed, error)

func (f fetchFunc) Fetch(ctx context.Context, sub model.Subscription) (model.Feed, error) {
	return f(ctx, sub)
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

	r := &runner.Runner{DB: db, Clock: fake, NewID: newID, Settings: prefs, Gate: runner.NewGate(2), AppURL: "https://moon.test"}
	r.Cache = &cache.Store{DB: db, Clock: fake, NewID: newID, Settings: prefs}
	claim := runner.Claim{ScriptID: newID(), RunID: newID(), Code: valid}
	now := fake.Now().UnixMilli()
	if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO scripts
		(id, name, code, interval_min, last_started_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		claim.ScriptID, "script", valid, 60, now, now, now); err != nil {
		t.Fatal(err)
	}

	return r, fake, claim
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

	if etag != rss.ETag([]byte(xml)) {
		t.Fatalf("incorrect output ETag %q", etag)
	}

	return xml
}

func state(t *testing.T, r *runner.Runner, id string) (status, reason, logs string, finished, next int64) {
	t.Helper()
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT last_status, last_error, last_logs, last_finished_at, next_run_at FROM scripts WHERE id = ?`, id).
		Scan(&status, &reason, &logs, &finished, &next)
	if err != nil {
		t.Fatal(err)
	}

	return status, reason, logs, finished, next
}

func seedCache(t *testing.T, r *runner.Runner, id, key string) {
	t.Helper()
	stored, err := r.Cache.Insert(t.Context(), id, r.NewID(), key, []byte(`"stored"`))
	if err != nil || !stored {
		t.Fatalf("seed cache %s: stored=%v, err=%v", key, stored, err)
	}
}

func assertCache(t *testing.T, r *runner.Runner, id, key, want string) {
	t.Helper()
	data, found, err := r.Cache.Lookup(t.Context(), id, key)
	if err != nil || found != (want != "") || string(data) != want {
		t.Fatalf("cache %s = %q, found=%v, err=%v, want %q", key, data, found, err, want)
	}
}

func TestRunPublishesAndSweepsOnlyUntouchedCache(t *testing.T) {
	r, fake, claim := fixture(t)
	seedCache(t, r, claim.ScriptID, "keep")
	seedCache(t, r, claim.ScriptID, "sweep")
	claim.Subscriptions = []model.Subscription{{Name: "unused"}}
	claim.Code = `local v = ctx.cache("keep", function() error("expected hit") end)
		ctx.log(v)
		ctx.cache("new", function() return false end)
		` + valid
	run(t, r, claim)

	xml := output(t, r, claim.ScriptID)
	if !strings.Contains(xml, r.AppURL+"/rss/"+claim.ScriptID+".xml") || !strings.Contains(xml, "<title>result</title>") {
		t.Fatalf("unexpected RSS: %s", xml)
	}

	status, reason, logs, finished, next := state(t, r, claim.ScriptID)
	if status != "succeeded" || reason != "" || logs != `["stored"]` || finished != fake.Now().UnixMilli() || next != fake.Now().Add(time.Hour).UnixMilli() {
		t.Fatalf("status=%s error=%s logs=%s finish=%d next=%d", status, reason, logs, finished, next)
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
	started, stopped := make(chan struct{}), make(chan struct{})
	r.Fetcher = fetchFunc(func(ctx context.Context, sub model.Subscription) (model.Feed, error) {
		if sub.Name == "blocked" {
			close(started)
			<-ctx.Done()
			close(stopped)

			return model.Feed{}, ctx.Err()
		}

		<-started

		return model.Feed{}, errors.New("subscription failing: upstream unavailable")
	})
	claim.Subscriptions = []model.Subscription{{Name: "blocked"}, {Name: "failing"}}
	claim.Code = `ctx.cache("new", function() return 42 end); ctx.log("before"); ctx.feeds(); ` + strings.Replace(valid, `"result"`, `"replacement"`, 1)
	run(t, r, claim)
	<-stopped

	status, reason, logs, _, _ := state(t, r, claim.ScriptID)
	if status != "failed" || !strings.Contains(reason, "subscription failing: upstream unavailable") || logs != `["before"]` {
		t.Fatalf("status=%s error=%s logs=%s", status, reason, logs)
	}

	if got := output(t, r, claim.ScriptID); got != previous {
		t.Fatalf("output changed to %s", got)
	}

	assertCache(t, r, claim.ScriptID, "old", `"stored"`)
	assertCache(t, r, claim.ScriptID, "new", "42")
}

func TestInvalidReturnReportsFieldPath(t *testing.T) {
	r, _, claim := fixture(t)
	claim.Code = `return {title="t",link="",description="",items={{guid="x",title="",link="",description="",pubDate="invalid"}}}`
	run(t, r, claim)
	status, reason, _, _, _ := state(t, r, claim.ScriptID)
	if status != "failed" || !strings.Contains(reason, "items[1].pubDate") {
		t.Fatalf("status=%s error=%s", status, reason)
	}
}
