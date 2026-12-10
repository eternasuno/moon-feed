package worker

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/netguard"
)

// Main runs one script in the current process as a worker and returns the exit status.
func Main() int {
	start, err := readStart(os.Stdin)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		return 1
	}

	soft, kill := memoryThresholds(start.Limits.Memory)
	debug.SetMemoryLimit(int64(min(soft, math.MaxInt64))) // #nosec G115 -- The soft limit is clamped to MaxInt64.
	go watchWorkerMemory(kill)

	deps := ServeDeps{Clock: clock.Real{}, Fetchers: HTTPFetchers(netguard.NewClient, &http.Client{})}
	if err := execute(context.Background(), deps, start, os.Stdin, os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		return 1
	}

	return 0
}

// watchWorkerMemory runs for the life of the worker process and exits it when memory use stays
// above the kill threshold.
func watchWorkerMemory(kill uint64) {
	ticker := time.NewTicker(10 * time.Millisecond)
	wd := watchdog{kill: kill}
	for range ticker.C {
		if wd.observe(memoryInUse()) {
			os.Exit(ExitMemory)
		}
	}
}
