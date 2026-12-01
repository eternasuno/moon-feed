// Package sandbox runs feed processors in isolated, resource-limited Lua runtimes.
package sandbox

import (
	"context"
	"strings"
	"time"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/item"
)

// MaxCodeBytes is the source size limit checked before compilation.
const MaxCodeBytes = 256 << 10

// FeedInfo contains the script-visible feed metadata.
type FeedInfo struct{ Name, URL, Title, Link string }

// Request contains the processor and its inputs.
type Request struct {
	Code string
	Item item.Item
	Feed FeedInfo
}

// Result contains the validated output on success and the original item otherwise.
type Result struct {
	Status item.Status
	Output item.Item
	Error  string
	Logs   []string
}

// Limits bounds VM resources and retained logs for one run.
type Limits struct {
	CPU      uint64
	Memory   uint64
	Timeout  time.Duration
	LogLines int
	LogBytes int
}

// DefaultLimits contains the standard processor limits.
var DefaultLimits = Limits{CPU: 50_000_000, Memory: 64 << 20, Timeout: 120 * time.Second, LogLines: 200, LogBytes: 64 << 10}

// Runner executes one isolated script per call. Its zero value uses DefaultLimits.
// With custom limits, unset CPU, memory and timeout use their defaults, while
// zero log lines permits only the truncation marker.
type Runner struct{ Limits Limits }

// Run classifies the first value returned by process. golua cannot interrupt a
// running VM from another goroutine, so mid-execution cancellation is bounded
// by the VM's time limit.
func (r Runner) Run(ctx context.Context, req Request) Result {
	result := Result{Status: item.StatusProcessed, Output: req.Item}
	if len(req.Code) <= MaxCodeBytes && strings.TrimSpace(req.Code) == "" {
		return result
	}

	limits := r.limits()
	logs := logBuffer{lineLimit: limits.LogLines, remaining: limits.LogBytes}
	err := execute(ctx, req.Code, limits, func(thread *lua.Thread, process lua.Value) error {
		return runProcess(thread, process, req, &logs, &result)
	})
	if err != nil {
		result = Result{Status: item.StatusFailed, Output: req.Item, Error: errorText(err.Error())}
	}

	result.Logs = logs.lines

	return result
}

func (r Runner) limits() Limits {
	limits := r.Limits
	if limits == (Limits{}) {
		return DefaultLimits
	}

	if limits.CPU == 0 {
		limits.CPU = DefaultLimits.CPU
	}

	if limits.Memory == 0 {
		limits.Memory = DefaultLimits.Memory
	}

	if limits.Timeout <= 0 {
		limits.Timeout = DefaultLimits.Timeout
	}

	return limits
}

func runProcess(thread *lua.Thread, process lua.Value, req Request, logs *logBuffer, result *Result) error {
	input := luaItem(thread.Runtime, req.Item)
	ctx := luaContext(thread.Runtime, req.Feed, logs)
	value, err := lua.Call1(thread, process, input, ctx)
	if err != nil {
		return err
	}

	if value.IsNil() {
		result.Status = item.StatusFiltered
		return nil
	}

	output, err := item.Validate(goValue(thread.Runtime, value, 0))
	if err != nil {
		return err
	}

	result.Output = output

	return nil
}
