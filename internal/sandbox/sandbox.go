// Package sandbox runs feed scripts in isolated, resource-limited Lua runtimes.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/model"
)

// Host supplies the feed, fetch, browser, LLM, cache, log, clock and sleep capabilities for one run.
type Host interface {
	Feeds(ctx context.Context) ([]model.FeedData, error)
	Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error)
	Unblock(ctx context.Context, req model.UnblockRequest) (string, error)
	LLM(ctx context.Context, req model.LLMRequest) (string, error)
	Decide(ctx context.Context, req model.DecisionRequest) ([]byte, error)
	CacheGet(ctx context.Context, key string) (data []byte, found bool, err error)
	CachePut(ctx context.Context, key string, data []byte) (stored bool, err error)
	Log(line string)
	Now() int64
	Sleep(ctx context.Context, d time.Duration) error
}

// Limits bounds VM memory and logs for one run.
type Limits struct {
	Memory             uint64
	LogLines, LogBytes int
}

// DefaultLimits contains the standard script limits. The context supplies the deadline.
var DefaultLimits = Limits{
	Memory:   128 << 20,
	LogLines: 1000, LogBytes: 256 << 10,
}

// Result contains the converted first return value and any failure.
type Result struct {
	Value any
	Err   error
}

// Run compiles and executes the script once with the supplied host and limits.
func Run(ctx context.Context, code string, host Host, lim Limits) (result Result) {
	defer recoverEngineError(&result.Err)
	if err := ctx.Err(); err != nil {
		return Result{Err: deadlineError(err)}
	}

	if lim.Memory == 0 {
		lim.Memory = DefaultLimits.Memory
	}

	run := execution{ctx: ctx, host: host, limits: lim}
	result.Value, result.Err = run.run(code)
	if run.cacheErr != nil {
		return Result{Err: run.cacheErr}
	}

	if err := ctx.Err(); err != nil {
		return Result{Err: deadlineError(err)}
	}

	result.Err = scriptError(result.Err)

	return result
}

type execution struct {
	ctx       context.Context
	host      Host
	limits    Limits
	cacheErr  error
	feeds     []model.FeedData
	feedsErr  error
	feedsRead bool
	logLines  int
	logBytes  int
	truncated bool
	zones     map[string]*time.Location
}

func (run *execution) run(code string) (value any, err error) {
	r, err := newRuntime(code)
	if err != nil {
		return nil, err
	}

	defer r.Close(&err)
	// golua v0.4.1 can release AST memory twice on a compile error under a quota.
	unit, _, err := r.CompileLuaChunk("script", []byte(code))
	if err != nil {
		return nil, err
	}

	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	thread := r.MainThread()
	_, err = thread.CallContext(lua.RuntimeContextDef{
		HardLimits: lua.RuntimeResources{
			Memory: run.limits.Memory, Millis: deadlineMillis(run.ctx),
		},
		RequiredFlags: safeFlags,
	}, func() error {
		env := environment(r)
		r.SetEnv(env, "ctx", lua.TableValue(run.luaContext(r)))
		chunk := r.LoadLuaUnit(unit, lua.TableValue(env))
		value, err = runChunk(thread, chunk, run.limits.Memory)

		return err
	})

	return value, err
}

func runChunk(t *lua.Thread, chunk lua.Callable, memory uint64) (any, error) {
	ret, err := lua.Call1(t, lua.FunctionValue(chunk))
	if err != nil {
		return nil, err
	}

	if ret.Type() != lua.TableType {
		return nil, errors.New("script must return a table")
	}

	// The returned table already lives within metered VM memory. This budget
	// is a safety net for expansion during conversion.
	value, err := convertWithMemoryBudget(ret, memory)
	if errors.Is(err, luavalue.ErrTooLarge) {
		return nil, fmt.Errorf("convert script return within VM memory limit: %w", err)
	}

	return value, err
}

func convertWithMemoryBudget(value lua.Value, memory uint64) (any, error) {
	budget := int(min(memory, uint64(math.MaxInt))) // #nosec G115 -- clamped to the int range.

	return luavalue.ToGo(value, budget)
}

func deadlineMillis(ctx context.Context) uint64 {
	if deadline, ok := ctx.Deadline(); ok {
		// Zero disables golua's time limit.
		return uint64(max(1, time.Until(deadline).Milliseconds())) // #nosec G115 -- max ensures a positive value.
	}

	return 0
}

func deadlineError(err error) error {
	return fmt.Errorf("run deadline exceeded: %w", err)
}

func scriptError(err error) error {
	if err == nil {
		return nil
	}

	var termination lua.ContextTerminationError
	if errors.As(err, &termination) {
		switch msg := termination.Error(); {
		case strings.HasPrefix(msg, "memory limit"):
			return errors.New("memory limit exceeded")
		case strings.HasPrefix(msg, "time limit"):
			return errors.New("run deadline exceeded")
		}
	}

	if luaErr, ok := lua.AsError(err); ok {
		message, _ := luaErr.Value().ToString()

		return errors.New(errorText(message))
	}

	message := err.Error()
	if text := errorText(message); text != message {
		return errors.New(text)
	}

	return err
}
