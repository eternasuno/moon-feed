package scenario

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func (f *fixture) assertCache(t *testing.T, id, key, want string) {
	t.Helper()
	data, found, err := f.cache.LookupWithinLimit(t.Context(), id, key, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}

	if found != (want != "") || string(data) != want {
		t.Fatalf("script %s cache key %q: present %t, %d bytes starting with %q; want present %t, %d bytes starting with %q",
			id, key, found, len(data), data[:min(len(data), 32)], want != "", len(want), want[:min(len(want), 32)])
	}
}

func TestCache_HitAndMiss(t *testing.T) {
	f := newFixture(t)
	const code = `
local value = ctx.cache("k", function() ctx.log("computed"); return {name="cached", values={7, false}} end)
assert(value.name == "cached" and #value.values == 2 and value.values[1] == 7 and value.values[2] == false)
` + emptyChannel
	id := f.createScript(t, "P", code)
	f.runDue(t)
	f.published(t, id, "Empty")
	f.assertCache(t, id, "k", `{"name":"cached","values":[7,false]}`)
	if logs := f.script(t, id).LastLogs; len(logs) != 1 || logs[0] != "computed" {
		t.Fatalf("miss did not compute once: %v", logs)
	}

	f.nextVersion(t, id, code)
	f.published(t, id, "Empty")
	if state := f.script(t, id); state.LastRun == nil || state.LastRun.Status != "succeeded" || len(state.LastLogs) != 0 {
		t.Fatalf("later run did not reuse cached value: %+v", state)
	}
}

func TestCache_ValuesThatAreNotStored(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		f := newFixture(t)
		const code = `
local n = 0
local function miss() n = n + 1; return nil end
assert(ctx.cache("k", miss) == nil and ctx.cache("k", miss) == nil and n == 2)
` + emptyChannel
		id := f.createScript(t, "P", code)
		f.runDue(t)
		f.published(t, id, "Empty")
		f.assertCache(t, id, "k", "")
	})
	t.Run("false is a hit", func(t *testing.T) {
		f := newFixture(t)
		id := f.createScript(t, "P", `assert(ctx.cache("k", function() return false end) == false); `+emptyChannel)
		f.runDue(t)
		f.published(t, id, "Empty")
		f.assertCache(t, id, "k", "false")
		f.nextVersion(t, id, `assert(ctx.cache("k", function() error("false miss") end) == false); `+emptyChannel)
		if run := f.script(t, id).LastRun; run == nil || run.Status != "succeeded" {
			t.Fatalf("false was not reused: %+v", run)
		}
	})
	for _, tc := range []struct{ name, fn, reason string }{
		{"raised error", `error("callback failed")`, "callback failed"},
		{"function", `return function() end`, "unsupported function"},
		{"NaN", `return 0.0/0.0`, "non-finite float"},
		{"invalid UTF-8", `return string.char(255)`, "invalid UTF-8"},
		{"cycle", `local a={}; a[1]=a; return a`, "cycle"},
		{"sparse array", `return {[2]=1}`, "sparse array"},
		{"mixed keys", `return {1, name="mixed"}`, "mixed keys"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			code := fmt.Sprintf(`ctx.cache("k", function() %s end); `, tc.fn) + emptyChannel
			id := f.createScript(t, "P", code)
			f.runDue(t)
			f.assertFailure(t, id, tc.reason)
			f.assertCache(t, id, "k", "")
			f.output(t, id, http.StatusNotFound)
		})
	}
}

func TestCache_CacheAtCapacity(t *testing.T) {
	f := newFixture(t)
	prefs := f.prefs.Get()
	prefs.DefaultCacheMiB = 2
	f.request(t, http.MethodPut, "/api/settings", prefs, http.StatusOK)
	const code = `
local full = string.rep("x", 2 * 1024 * 1024 - 2)
assert(ctx.cache("existing", function() return full end) == full)
assert(ctx.cache("overflow", function() return "new" end) == "new")
` + emptyChannel
	id := f.createScript(t, "P", code)
	f.runDue(t)
	f.published(t, id, "Empty")
	f.assertCache(t, id, "existing", `"`+strings.Repeat("x", (2<<20)-2)+`"`)
	f.assertCache(t, id, "overflow", "")
}

func TestCache_SweepAfterASuccessfulRun(t *testing.T) {
	synctest.Test(t, cacheSweepAfterASuccessfulRun)
}

func cacheSweepAfterASuccessfulRun(t *testing.T) {
	f := newFixture(t)
	const seed = `ctx.cache("k1", function() return 1 end); ctx.cache("k2", function() return 2 end); `
	id := f.createScript(t, "P", seed+emptyChannel)
	f.runDue(t)
	f.assertCache(t, id, "k1", "1")
	f.assertCache(t, id, "k2", "2")
	before := f.output(t, id, http.StatusOK).Body.String()
	const fail = `ctx.cache("k3", function() return 3 end); error("after cache write")`
	f.nextVersion(t, id, fail)
	f.assertFailure(t, id, "after cache write")
	f.assertCache(t, id, "k1", "1")
	f.assertCache(t, id, "k2", "2")
	f.assertCache(t, id, "k3", "3")
	if got := f.output(t, id, http.StatusOK).Body.String(); got != before {
		t.Fatal("failed run published output")
	}

	const touch = `assert(ctx.cache("k1", function() error("k1 missing") end) == 1); `
	success := touch + strings.Replace(emptyChannel, `"Empty"`, `"After sweep"`, 1)
	f.nextVersion(t, id, success)
	f.published(t, id, "After sweep")
	f.assertCache(t, id, "k1", "1")
	f.assertCache(t, id, "k2", "")
	f.assertCache(t, id, "k3", "")

	f.nextVersion(t, id, seed+emptyChannel)
	f.assertCacheSweepRollsBack(t, id, success)
}

// Abort a sweep at the SQLite boundary and verify the publication rolls back.
func (f *fixture) assertCacheSweepRollsBack(t *testing.T, id, code string) {
	t.Helper()
	before := f.output(t, id, http.StatusOK).Body.String()
	const rejectSweep = `CREATE TRIGGER reject_sweep BEFORE DELETE ON cache_entries
		BEGIN SELECT RAISE(ABORT, 'fixture rejected cache sweep'); END`
	if _, err := f.db.Write.ExecContext(t.Context(), rejectSweep); err != nil {
		t.Fatal(err)
	}

	f.patchScript(t, id, catalog.ScriptPatch{Code: &code})
	f.clock.Advance(time.Hour)
	run := f.launchScheduler(t.Context())
	t.Cleanup(run.stop)
	select {
	case <-f.clock.ready:
		f.drainRuns(t)
	case <-run.done:
	}

	synctest.Wait()
	select {
	case <-run.done:
	default:
		t.Fatal("scheduler kept running after cache sweep finalization")
	}

	if run.err == nil {
		t.Fatal("scheduler did not surface a database error on cache sweep")
	}

	assertContains(t, run.err.Error(), "fixture rejected cache sweep")
	if got := f.output(t, id, http.StatusOK).Body.String(); got != before {
		t.Fatal("output committed despite failed sweep")
	}

	f.assertCache(t, id, "k1", "1")
	f.assertCache(t, id, "k2", "2")
}

func TestCache_SavingANewScriptVersionKeepsTheCache(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", `ctx.cache("k", function() return "saved" end); `+emptyChannel)
	f.runDue(t)
	f.assertCache(t, id, "k", `"saved"`)
	const revised = `local title=ctx.cache("k", function() error("cache was lost") end); return {title=title, link="", description="", items={}}`
	f.patchScript(t, id, catalog.ScriptPatch{Code: new(revised)})
	f.assertCache(t, id, "k", `"saved"`)
	f.clock.Advance(time.Hour)
	f.runDue(t)
	f.published(t, id, "saved")
}
