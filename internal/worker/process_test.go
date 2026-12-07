//go:build workerprocess

package worker_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/worker"
)

const (
	processTimeout = 30 * time.Second
	parentEnvKey   = "MOONFEED_WORKER_TEST_PARENT_ONLY"
	processScript  = `
		ctx.log("starting")
		local cached = ctx.cache("key", function() return false end)
		local answer = ctx.llm("prompt", {system = "system"})
		assert(cached == false)
		return {title = answer, link = "https://example.test/", description = "Updates", items = {{
			guid = "process-item", title = "Item", link = "", description = "", pubDate = ctx.now(),
		}}}
	`
)

var retainedWorkerMemory [][]byte

func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "worker":
			if _, found := os.LookupEnv(parentEnvKey); found {
				panic("worker inherited parent environment")
			}

			os.Exit(worker.Main())
		case "worker-hog":
			go allocateWorkerMemory()
			os.Exit(worker.Main())
		case "worker-crash":
			panic("worker fixture crash")
		}
	}

	os.Exit(m.Run())
}

func allocateWorkerMemory() {
	pageSize := os.Getpagesize()
	for range 1024 {
		chunk := make([]byte, 1<<20)
		for i := 0; i < len(chunk); i += pageSize {
			chunk[i] = 1
		}

		retainedWorkerMemory = append(retainedWorkerMemory, chunk)
		time.Sleep(time.Millisecond)
	}
}

type readyProcessHost struct {
	pipeHost
	ready chan struct{}
}

func (h *readyProcessHost) Log(line string) {
	h.pipeHost.Log(line)
	if line == "ready" {
		close(h.ready)
	}
}

type exitRecordingSpawner struct {
	worker.ExecSpawner
	exits chan int
}

func (s exitRecordingSpawner) Spawn() (worker.Process, error) {
	process, err := s.ExecSpawner.Spawn()
	if err != nil {
		return nil, err
	}

	return exitRecordingProcess{Process: process, exits: s.exits}, nil
}

type exitRecordingProcess struct {
	worker.Process
	exits chan<- int
}

func (p exitRecordingProcess) Wait() (int, error) {
	code, err := p.Process.Wait()
	p.exits <- code

	return code, err
}

func startProcessRun(ctx context.Context, client *worker.Client, host worker.ParentHost, start worker.Start) <-chan worker.Result {
	result := make(chan worker.Result, 1)
	go func() { result <- client.Run(ctx, host, start) }()

	return result
}

func awaitProcessRun(ctx context.Context, t *testing.T, result <-chan worker.Result) worker.Result {
	t.Helper()
	select {
	case res := <-result:
		return res
	case <-ctx.Done():
		t.Fatalf("worker did not return before timeout: %v", ctx.Err())

		return worker.Result{}
	}
}

func assertProcessScript(ctx context.Context, t *testing.T, client *worker.Client) {
	t.Helper()
	host := &pipeHost{cache: make(map[string][]byte)}
	before := time.Now().UnixMilli()
	start := pipeScript(processScript)
	start.WantFeed = true
	result := awaitProcessRun(ctx, t, startProcessRun(ctx, client, host, start))
	after := time.Now().UnixMilli()
	assertPipeTitle(t, result, "answer", 1)
	if result.Feed == nil || result.Feed.Title != "answer" || len(result.Feed.Items) != 1 || result.Feed.Items[0].GUID != "process-item" {
		t.Fatalf("worker returned feed %#v, want answer with process-item", result.Feed)
	}

	now := result.Feed.Items[0].PubDate
	if now < before || now > after {
		t.Fatalf("ctx.now() returned %d, want milliseconds in [%d, %d]", now, before, after)
	}

	if built := result.Built.UnixMilli(); built < now || built > after || !strings.Contains(string(result.XML), "process-item") {
		t.Fatalf("worker built = %d, XML = %s, want build within [%d, %d] containing process-item", built, result.XML, now, after)
	}
	want := []string{"log starting", "get key", "put key false", "llm prompt system"}
	if !reflect.DeepEqual(host.events, want) {
		t.Fatalf("host events = %q, want %q", host.events, want)
	}
}

func TestProcessRunsScript(t *testing.T) {
	t.Setenv(parentEnvKey, "parent-only")
	ctx, cancel := context.WithTimeout(t.Context(), processTimeout)
	defer cancel()
	client := worker.Client{Spawner: worker.ExecSpawner{}}
	assertProcessScript(ctx, t, &client)
}

func TestProcessKillsStuckWorker(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), processTimeout)
	defer cancel()
	runCtx, stop := context.WithCancelCause(ctx)
	defer stop(nil)

	spawner := exitRecordingSpawner{exits: make(chan int, 2)}
	client := worker.Client{Spawner: spawner}
	host := &readyProcessHost{ready: make(chan struct{})}
	pending := startProcessRun(runCtx, &client, host, pipeScript(`ctx.log("ready") while true do end`))
	select {
	case <-host.ready:
	case res := <-pending:
		t.Fatalf("worker returned before ready: %+v", res)
	case <-ctx.Done():
		t.Fatalf("worker did not log ready: %v", ctx.Err())
	}

	cause := errors.New("cancel stuck worker")
	cancelledAt := time.Now()
	stop(cause)
	if res := awaitProcessRun(ctx, t, pending); !errors.Is(res.Err, cause) {
		t.Fatalf("Run error = %v, want %v", res.Err, cause)
	}

	select {
	case exit := <-spawner.exits:
		if exit == 0 {
			t.Fatal("stuck worker returned a successful exit status")
		}
	default:
		t.Fatal("Run returned before reaping the worker")
	}

	t.Logf("cancel to reap: %s", time.Since(cancelledAt))
	assertProcessScript(ctx, t, &client)
}

func TestProcessWatchdogExit(t *testing.T) {
	spawner := worker.ExecSpawner{Args: []string{"worker-hog"}}
	assertProcessMemoryError(t, spawner, `while true do end`, worker.ExitMemory)
}

func TestProcessWorkerCrash(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), processTimeout)
	defer cancel()
	client := worker.Client{Spawner: worker.ExecSpawner{Args: []string{"worker-crash"}}}
	res := awaitProcessRun(ctx, t, startProcessRun(ctx, &client, &pipeHost{}, pipeScript(`return {}`)))
	var engineErr *worker.EngineError
	if !errors.As(res.Err, &engineErr) {
		t.Fatalf("Run error = %v, want *worker.EngineError", res.Err)
	}

	if engineErr.Exit != 2 || !strings.Contains(engineErr.Diagnostics, "worker fixture crash") {
		t.Fatalf("worker exit = %d, diagnostics = %q, want exit 2 and fixture panic", engineErr.Exit, engineErr.Diagnostics)
	}
}

func TestProcessScriptMemoryQuota(t *testing.T) {
	assertProcessMemoryError(t, worker.ExecSpawner{}, `local s = "x" while true do s = s .. s end`, 0)
}

func assertProcessMemoryError(t *testing.T, spawn worker.ExecSpawner, code string, wantExit int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), processTimeout)
	defer cancel()
	spawner := exitRecordingSpawner{ExecSpawner: spawn, exits: make(chan int, 1)}
	client := worker.Client{Spawner: spawner}
	start := pipeScript(code)
	start.Limits.Memory = 16 << 20
	res := awaitProcessRun(ctx, t, startProcessRun(ctx, &client, &pipeHost{}, start))
	if res.Err == nil || res.Err.Error() != "memory limit exceeded" {
		t.Fatalf("Run error = %v, want memory limit exceeded", res.Err)
	}

	select {
	case exit := <-spawner.exits:
		if exit != wantExit {
			t.Fatalf("worker exit = %d, want %d", exit, wantExit)
		}
	default:
		t.Fatal("Run returned before reaping the worker")
	}
}
