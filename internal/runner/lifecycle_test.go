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
	r.Fetcher = fetchFunc(func(ctx context.Context, _ model.Subscription) (model.Feed, error) {
		close(entered)
		select {
		case <-ctx.Done():
			return model.Feed{}, ctx.Err()
		case <-release:
			return model.Feed{}, nil
		}
	})
	claim.Subscriptions = []model.Subscription{{ID: "blocked"}}
	claim.Code = `ctx.log("started"); ctx.feeds(); ` + valid
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, claim) }()
	<-entered

	return release, done
}

func TestRunDeadlineUsesInjectedClock(t *testing.T) {
	r, fake, claim := fixture(t)
	_, done := blockedRun(t.Context(), t, r, claim)
	fake.Advance(time.Duration(r.Settings.Get().RunDeadlineSec) * time.Second)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	status, reason, logs, finished, next := state(t, r, claim.ScriptID)
	if status != "failed" || !strings.Contains(reason, "run deadline exceeded") || logs != `["started"]` || finished != fake.Now().UnixMilli() || next != fake.Now().Add(time.Hour).UnixMilli() {
		t.Fatalf("status=%s error=%s logs=%s finish=%d next=%d", status, reason, logs, finished, next)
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

	var finished, next sql.NullInt64
	if err := r.DB.Read.QueryRowContext(t.Context(), `SELECT last_finished_at, next_run_at FROM scripts WHERE id = ?`, claim.ScriptID).Scan(&finished, &next); err != nil {
		t.Fatal(err)
	}

	if finished.Valid || next.Valid {
		t.Fatalf("shutdown finalized the claim: finish=%v next=%v", finished, next)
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
	if status != "succeeded" || finished != fake.Now().UnixMilli() || next != fake.Now().Add(30*time.Minute).UnixMilli() {
		t.Fatalf("status=%s finish=%d next=%d", status, finished, next)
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

	if got := counts(t, r); got != [3]int{} {
		t.Fatalf("rows after deletion: scripts, outputs, cache = %v", got)
	}
}
