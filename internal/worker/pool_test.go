package worker_test

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/worker"
)

type executorFunc func(context.Context, sandbox.Request) sandbox.Result

func (f executorFunc) Run(ctx context.Context, req sandbox.Request) sandbox.Result {
	return f(ctx, req)
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-t.Context().Done():
		t.Fatal("test context canceled while waiting for worker")
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for worker")
	}

	var zero T

	return zero
}

func startPool(t *testing.T, p *worker.Pool) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	p.Start(ctx)
	t.Cleanup(func() {
		cancel()
		p.Wait()
	})

	return cancel
}

func TestPoolConcurrency(t *testing.T) {
	for _, increase := range []bool{false, true} {
		name := "release slot"
		if increase {
			name = "increase limit and notify"
		}

		t.Run(name, func(t *testing.T) { testPoolConcurrency(t, increase) })
	}
}

func testPoolConcurrency(t *testing.T, increase bool) {
	t.Helper()
	p, _, feedID := newPool(t)
	var third string
	for _, title := range []string{"first", "second", "third"} {
		third = seedJob(t, p, seedTracked(t, p, feedID, title), item.Item{Title: title})
	}

	var limit atomic.Int32
	limit.Store(2)
	checks := make(chan struct{}, 8)
	p.Settings = func() settings.Settings {
		select {
		case checks <- struct{}{}:
		default:
		}

		return settings.Settings{Global: settings.Global{WorkerConcurrency: int(limit.Load())}}
	}
	started, release := blockExecutions(p)
	startPool(t, p)
	first, second := receive(t, started), receive(t, started)
	for range 8 {
		receive(t, checks)
	}

	if first == second || first == "third" || second == "third" || claimedAt(t, p, third).Valid {
		t.Fatalf("expected first two jobs running and third unclaimed, got %q and %q", first, second)
	}

	if increase {
		limit.Store(3)
		p.Notify()
	} else {
		release <- struct{}{}
	}

	if title := receive(t, started); title != "third" {
		t.Fatalf("next execution = %q, want third", title)
	}
}

func blockExecutions(p *worker.Pool) (<-chan string, chan<- struct{}) {
	started := make(chan string, 3)
	release := make(chan struct{}, 1)
	p.Exec = executorFunc(func(ctx context.Context, req sandbox.Request) sandbox.Result {
		started <- req.Item.Title
		select {
		case <-release:
		case <-ctx.Done():
		}

		return sandbox.Result{Status: item.StatusProcessed, Output: req.Item}
	})

	return started, release
}

func TestPoolShutdownLeavesExecutingJobClaimed(t *testing.T) {
	p, _, feedID := newPool(t)
	jobID := seedJob(t, p, seedTracked(t, p, feedID, "id:a"), item.Item{Title: "running"})
	p.Settings = func() settings.Settings { return settings.Settings{Global: settings.Global{WorkerConcurrency: 1}} }
	started, _ := blockExecutions(p)
	cancel := startPool(t, p)

	receive(t, started)
	cancel()
	p.Wait()

	if !claimedAt(t, p, jobID).Valid || rowCount(t, p, `SELECT COUNT(*) FROM output_items`) != 0 {
		t.Fatal("shutdown changed the claimed job or wrote an output")
	}
}

func TestPoolRetriesCommitWithoutReexecution(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, clock, feedID := newPool(t)
		trackedID := seedTracked(t, p, feedID, "id:a")
		jobID := seedJob(t, p, trackedID, item.Item{Title: "upstream"})
		execSQL(t, p, `CREATE TRIGGER reject_output BEFORE INSERT ON output_items
			BEGIN SELECT RAISE(ABORT, 'test output write failed'); END`)

		p.Settings = func() settings.Settings { return settings.Settings{Global: settings.Global{WorkerConcurrency: 1}} }
		var executions int
		p.Exec = executorFunc(func(_ context.Context, _ sandbox.Request) sandbox.Result {
			executions++

			return sandbox.Result{Status: item.StatusProcessed, Output: item.Item{Title: "processed"}}
		})
		startPool(t, p)
		synctest.Wait()

		if executions != 1 || !claimedAt(t, p, jobID).Valid || rowCount(t, p, `SELECT COUNT(*) FROM output_items`) != 0 {
			t.Fatal("expected one execution and a rolled-back commit with the job still claimed")
		}

		execSQL(t, p, `DROP TRIGGER reject_output`)
		clock.Advance(time.Second)
		synctest.Wait()

		if jobs := rowCount(t, p, `SELECT COUNT(*) FROM jobs`); jobs != 0 {
			t.Fatalf("jobs after commit retry = %d, want 0", jobs)
		}

		if output := readOutput(t, p, trackedID); output.status != item.StatusProcessed || output.content.Title != "processed" {
			t.Fatalf("unexpected output after commit retry: %+v", output)
		}

		if executions != 1 {
			t.Fatalf("executions after commit retry = %d, want 1", executions)
		}
	})
}

func TestRunOneEmpty(t *testing.T) {
	p, _, _ := newPool(t)
	if got, err := p.RunOne(t.Context()); err != nil || got {
		t.Fatalf("RunOne = %t, %v, want false, nil", got, err)
	}
}
