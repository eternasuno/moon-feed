package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/apperr"
)

const safeFlags = lua.ComplyCpuSafe | lua.ComplyMemSafe | lua.ComplyIoSafe | lua.ComplyTimeSafe

// Check compiles a script and checks its top-level definition of process.
func (r Runner) Check(code string) error {
	limits := Limits{CPU: 1_000_000, Memory: 8 << 20, Timeout: time.Second}
	if err := execute(context.Background(), code, limits, nil); err != nil {
		return apperr.Script(errorText(err.Error()))
	}

	return nil
}

func execute(ctx context.Context, code string, limits Limits, run func(*lua.Thread, lua.Value) error) (err error) {
	if len(code) > MaxCodeBytes {
		return errors.New("script exceeds 256 KiB")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("internal script engine error: %v", value)
		}
	}()
	runtime := lua.New(io.Discard)
	defer runtime.Close(&err)

	// golua v0.4.1 can release AST memory twice on a compile error under a quota.
	unit, _, err := runtime.CompileLuaChunk("script", []byte(code))
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	millis := timeoutMillis(ctx, limits.Timeout)
	thread := runtime.MainThread()
	_, err = thread.CallContext(lua.RuntimeContextDef{
		HardLimits:    lua.RuntimeResources{Cpu: limits.CPU, Memory: limits.Memory, Millis: millis},
		RequiredFlags: safeFlags,
	}, func() error {
		env := environment(runtime)
		chunk := runtime.LoadLuaUnit(unit, lua.TableValue(env))

		return callChunk(thread, lua.FunctionValue(chunk), env, run)
	})

	return scriptError(err, millis)
}

func callChunk(thread *lua.Thread, chunk lua.Value, env *lua.Table, run func(*lua.Thread, lua.Value) error) error {
	if err := lua.Call(thread, chunk, nil, lua.NewTerminationWith(thread.CurrentCont(), 0, false)); err != nil {
		return err
	}

	process := env.Get(lua.StringValue("process"))
	if _, ok := process.TryCallable(); !ok {
		return errors.New("process is missing")
	}

	if run == nil {
		return nil
	}

	return run(thread, process)
}

func timeoutMillis(ctx context.Context, timeout time.Duration) uint64 {
	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline))
	}

	// Zero disables golua's time limit, even for a sub-millisecond deadline.
	return uint64(max(1, timeout.Milliseconds()))
}

func scriptError(err error, millis uint64) error {
	var termination lua.ContextTerminationError
	if errors.As(err, &termination) {
		msg := termination.Error()
		switch {
		case strings.HasPrefix(msg, "CPU limit"):
			return errors.New("CPU step limit exceeded")
		case strings.HasPrefix(msg, "memory limit"):
			return errors.New("memory limit exceeded")
		case strings.HasPrefix(msg, "time limit"):
			return fmt.Errorf("time limit exceeded (%g s)", float64(millis)/1000)
		}
	}

	if luaErr, ok := lua.AsError(err); ok {
		message, _ := luaErr.Value().ToString()
		return errors.New(message)
	}

	return err
}

func errorText(message string) string {
	const maxErrorBytes = 4 << 10

	if len(message) > maxErrorBytes {
		end := maxErrorBytes
		for end > 0 && !utf8.RuneStart(message[end]) {
			end--
		}

		message = strings.Clone(message[:end])
	}

	return strings.ToValidUTF8(message, "")
}
