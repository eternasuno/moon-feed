// Package sandbox runs feed scripts in isolated, resource-limited Lua runtimes.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/model"
)

// Host supplies the feed, fetch, LLM, cache, log and clock capabilities for one run.
type Host interface {
	Feeds(ctx context.Context) ([]model.Feed, error)
	Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error)
	LLM(ctx context.Context, req model.LLMRequest) (string, error)
	CacheGet(ctx context.Context, key string) (data []byte, found bool, err error)
	CachePut(ctx context.Context, key string, data []byte) (stored bool, err error)
	Log(line string)
	Now() int64
}

// Limits bounds resources, value sizes and logs for one run.
type Limits struct {
	CPU, Memory                   uint64
	MaxEntryBytes, MaxOutputBytes int
	LogLines, LogBytes            int
}

// DefaultLimits contains the standard script limits. The context supplies the deadline.
var DefaultLimits = Limits{
	CPU: 500_000_000, Memory: 128 << 20,
	MaxEntryBytes: 1 << 20, MaxOutputBytes: 8 << 20,
	LogLines: 1000, LogBytes: 256 << 10,
}

// Result contains the converted first return value, retained logs and any failure.
type Result struct {
	Value any
	Logs  []string
	Err   error
}

// Run compiles and executes the script once with the supplied host and limits.
func Run(ctx context.Context, code string, host Host, lim Limits) (result Result) {
	defer recoverEngineError(&result.Err)
	if err := ctx.Err(); err != nil {
		return Result{Err: deadlineError(err)}
	}

	if lim.CPU == 0 {
		lim.CPU = DefaultLimits.CPU
	}

	if lim.Memory == 0 {
		lim.Memory = DefaultLimits.Memory
	}

	run := execution{ctx: ctx, host: host, limits: lim}
	defer func() { result.Logs = run.logs }()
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
	feeds     []model.Feed
	feedsErr  error
	feedsRead bool
	logs      []string
	logBytes  int
	truncated bool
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
			Cpu: run.limits.CPU, Memory: run.limits.Memory, Millis: deadlineMillis(run.ctx),
		},
		RequiredFlags: safeFlags,
	}, func() error {
		env := environment(r)
		r.SetEnv(env, "ctx", lua.TableValue(run.luaContext(r)))
		chunk := r.LoadLuaUnit(unit, lua.TableValue(env))
		value, err = runChunk(thread, chunk, run.limits.MaxOutputBytes)

		return err
	})

	return value, err
}

func runChunk(t *lua.Thread, chunk lua.Callable, maxOutputBytes int) (any, error) {
	ret, err := lua.Call1(t, lua.FunctionValue(chunk))
	if err != nil {
		return nil, err
	}

	if ret.Type() != lua.TableType {
		return nil, errors.New("script must return a table")
	}

	// The conversion budget includes JSON escapes and HTML that RSS rendering may strip.
	return luavalue.ToGo(ret, 4*maxOutputBytes)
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
		case strings.HasPrefix(msg, "CPU limit"):
			return errors.New("CPU step limit exceeded")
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
