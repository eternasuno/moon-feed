package runner_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/runner"
)

func blockedRun(ctx context.Context, t *testing.T, r *runner.Runner, claim runner.Claim) (chan struct{}, <-chan error) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	useFetchers(r, fetchFunc(func(ctx context.Context, _ model.Feed) (model.FeedData, error) {
		close(entered)
		select {
		case <-ctx.Done():
			return model.FeedData{}, ctx.Err()
		case <-release:
			return model.FeedData{}, nil
		}
	}), nil)
	claim.Feeds = []model.Feed{{ID: "blocked"}}
	claim.Code = `ctx.log("started"); ctx.feeds(); ` + valid
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, claim) }()
	<-entered

	return release, done
}

func TestRunDeadlineUsesInjectedClock(t *testing.T) {
	r, fake, claim := fixture(t)
	claim.Limits.Timeout = 30 * time.Second
	_, done := blockedRun(t.Context(), t, r, claim)
	fake.Advance(30 * time.Second)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	status, reason, logs, finished, next := state(t, r, claim.ScriptID)
	if status != "failed" || !strings.Contains(reason, "run deadline exceeded") || logs != `["started"]` || finished != fake.Now().UnixMilli() || !next.Valid || next.Int64 != fake.Now().Add(time.Hour).UnixMilli() {
		t.Fatalf("status=%s error=%s logs=%s finish=%d next=%v", status, reason, logs, finished, next)
	}
}

func TestRunShutdownLeavesClaimForRecovery(t *testing.T) {
	r, _, claim := fixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, done := blockedRun(ctx, t, r, claim)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	var next sql.NullInt64
	var state, runID string
	var started int64
	if err := r.DB.Read.QueryRowContext(t.Context(), `SELECT state, run_id, started_at, next_run_at FROM jobs WHERE script_id = ?`, claim.ScriptID).Scan(&state, &runID, &started, &next); err != nil {
		t.Fatal(err)
	}

	if state != "running" || runID != claim.RunID || started != claim.StartedAt || next.Valid || len(history(t, r, claim.ScriptID)) != 0 {
		t.Fatalf("shutdown changed the claim: state=%s run=%s started=%d next=%v", state, runID, started, next)
	}
}

func TestRunFinishesWithCurrentInterval(t *testing.T) {
	r, fake, claim := fixture(t)
	release, done := blockedRun(t.Context(), t, r, claim)
	if _, err := r.DB.Write.ExecContext(t.Context(), `UPDATE scripts SET interval_min = ?, code = ? WHERE id = ?`, 30, "error('edited')", claim.ScriptID); err != nil {
		t.Fatal(err)
	}

	fake.Advance(5 * time.Minute)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	status, _, _, finished, next := state(t, r, claim.ScriptID)
	if status != "succeeded" || finished != fake.Now().UnixMilli() || !next.Valid || next.Int64 != fake.Now().Add(30*time.Minute).UnixMilli() {
		t.Fatalf("status=%s finish=%d next=%v", status, finished, next)
	}
}

func TestRunDeletedScriptCommitsNothing(t *testing.T) {
	r, _, claim := fixture(t)
	seedCache(t, r, claim.ScriptID, "old")
	release, done := blockedRun(t.Context(), t, r, claim)
	if _, err := r.DB.Write.ExecContext(t.Context(), `DELETE FROM scripts WHERE id = ?`, claim.ScriptID); err != nil {
		t.Fatal(err)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if got := counts(t, r); got != [5]int{} {
		t.Fatalf("rows after deletion: scripts, outputs, cache, jobs, runs = %v", got)
	}
}

func TestRunFinishesAfterPauseWithoutRescheduling(t *testing.T) {
	r, fake, claim := fixture(t)
	release, done := blockedRun(t.Context(), t, r, claim)
	if _, err := r.DB.Write.ExecContext(t.Context(), `UPDATE scripts SET status = 'paused' WHERE id = ?`, claim.ScriptID); err != nil {
		t.Fatal(err)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	status, _, _, _, next := state(t, r, claim.ScriptID)
	var jobState string
	var runID sql.NullString
	var started, success sql.NullInt64
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT state, run_id, started_at, last_success_at FROM jobs WHERE script_id = ?`, claim.ScriptID).
		Scan(&jobState, &runID, &started, &success)
	if err != nil || status != "succeeded" || next.Valid || jobState != "idle" || runID.Valid || started.Valid || !success.Valid || success.Int64 != fake.Now().UnixMilli() {
		t.Fatalf("paused completion: status=%s next=%v job=%s run=%v started=%v success=%v err=%v", status, next, jobState, runID, started, success, err)
	}

	output(t, r, claim.ScriptID)
}

func TestRunWithStaleIDWritesNothingOnFinish(t *testing.T) {
	r, _, claim := fixture(t)
	seedCache(t, r, claim.ScriptID, "keep")
	release, done := blockedRun(t.Context(), t, r, claim)
	replacement := claim
	replacement.RunID = r.NewID()
	claimJob(t, r, replacement)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	var runID, jobState string
	var started int64
	var next, success sql.NullInt64
	err := r.DB.Read.QueryRowContext(t.Context(), `SELECT state, run_id, started_at, next_run_at, last_success_at FROM jobs WHERE script_id = ?`, claim.ScriptID).
		Scan(&jobState, &runID, &started, &next, &success)
	if err != nil || jobState != "running" || runID != replacement.RunID || started != replacement.StartedAt || next.Valid || success.Valid {
		t.Fatalf("replacement job changed: state=%s run=%s started=%d next=%v success=%v err=%v", jobState, runID, started, next, success, err)
	}

	if got := counts(t, r); got != [5]int{1, 0, 1, 1, 0} {
		t.Fatalf("stale finish changed row counts: %v", got)
	}

	assertCache(t, r, claim.ScriptID, "keep", `"stored"`)
}

func TestRunFinishesWithCurrentDefaultInterval(t *testing.T) {
	r, fake, claim := fixture(t)
	if _, err := r.DB.Write.ExecContext(t.Context(), `UPDATE scripts SET interval_min = NULL WHERE id = ?`, claim.ScriptID); err != nil {
		t.Fatal(err)
	}

	release, done := blockedRun(t.Context(), t, r, claim)
	cfg := r.Settings.Get()
	cfg.DefaultIntervalMin = 90
	if err := r.Settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	status, _, _, _, next := state(t, r, claim.ScriptID)
	if status != "succeeded" || !next.Valid || next.Int64 != fake.Now().Add(90*time.Minute).UnixMilli() {
		t.Fatalf("status=%s next=%v", status, next)
	}
}
