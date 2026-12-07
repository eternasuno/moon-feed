package worker

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/sandbox"
)

type scriptedSpawner struct {
	process Process
	err     error
}

func (s scriptedSpawner) Spawn() (Process, error) { return s.process, s.err }

type scriptedProcess struct {
	stdin     *io.PipeWriter
	stdout    *io.PipeReader
	killed    chan struct{}
	exited    chan struct{}
	exit      int
	waitCalls int
}

func newScriptedClient(t *testing.T, exit int, child func(*io.PipeReader, *io.PipeWriter)) (*Client, *scriptedProcess) {
	t.Helper()
	input, stdin := io.Pipe()
	stdout, output := io.Pipe()
	p := &scriptedProcess{stdin: stdin, stdout: stdout, killed: make(chan struct{}), exited: make(chan struct{}), exit: exit}
	go func() {
		defer close(p.exited)
		defer output.Close()
		defer input.Close()
		if _, err := ReadStart(input); err != nil {
			return
		}

		child(input, output)
	}()

	return &Client{Spawner: scriptedSpawner{process: p}}, p
}

func (p *scriptedProcess) Stdin() io.Writer  { return p.stdin }
func (p *scriptedProcess) Stdout() io.Reader { return p.stdout }

func (p *scriptedProcess) Kill() error {
	close(p.killed)
	_ = p.stdin.Close()
	_ = p.stdout.Close()

	return nil
}

func (p *scriptedProcess) Wait() (int, error) {
	p.waitCalls++
	<-p.exited

	return p.exit, nil
}

func (p *scriptedProcess) Diagnostics() string { return "scripted stderr" }

func (p *scriptedProcess) assertReaped(t *testing.T, killed bool) {
	t.Helper()
	if p.waitCalls != 1 {
		t.Errorf("Wait called %d times, want 1", p.waitCalls)
	}

	select {
	case <-p.killed:
		if !killed {
			t.Error("worker was killed")
		}
	default:
		if killed {
			t.Error("worker was not killed")
		}
	}
}

type scriptedHost struct {
	ParentHost
	get func(context.Context) ([]byte, bool, error)
}

func (h scriptedHost) CacheGet(ctx context.Context, _ string) ([]byte, bool, error) {
	return h.get(ctx)
}

func TestClientDone(t *testing.T) {
	for _, tc := range []struct {
		name   string
		done   done
		value  any
		err    string
		engine bool
	}{
		{name: "success", done: done{Value: []byte(`[7,1.0,"text"]`)}, value: []any{int64(7), 1.0, "text"}},
		{name: "script error", done: done{Failed: true, Err: "script error"}, err: "script error"},
		{name: "invalid value", done: done{Value: []byte(`!`)}, engine: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, p := newScriptedClient(t, 0, func(_ *io.PipeReader, output *io.PipeWriter) {
				_ = writeFrame(output, &frame{Kind: kindDone, Done: tc.done}, testFrameLimit)
			})
			result := client.Run(t.Context(), nil, workerScript("return {}"))
			if tc.engine {
				var engine *EngineError
				if !errors.As(result.Err, &engine) || engine.Cause == nil {
					t.Fatalf("invalid value returned %v, want EngineError with cause", result.Err)
				}
			} else if !reflect.DeepEqual(result.Value, tc.value) || errorText(result.Err) != tc.err || result.Logs != nil {
				t.Fatalf("Run = %#v, want value %#v, error %q, nil logs", result, tc.value, tc.err)
			}

			p.assertReaped(t, false)
		})
	}
}

func TestClientMissingDone(t *testing.T) {
	for _, tc := range []struct {
		name string
		wire []byte
		exit int
	}{
		{name: "clean exit"},
		{name: "watchdog at frame boundary", exit: ExitMemory},
		{name: "watchdog during body", wire: []byte{0, 0, 0, 2, 1}, exit: ExitMemory},
		{name: "watchdog after header", wire: []byte{0, 0, 0, 2}, exit: ExitMemory},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, p := newScriptedClient(t, tc.exit, func(_ *io.PipeReader, output *io.PipeWriter) {
				if len(tc.wire) != 0 {
					_, _ = output.Write(tc.wire)
				}
			})
			result := client.Run(t.Context(), nil, workerScript("return {}"))
			if tc.exit == ExitMemory {
				if errorText(result.Err) != "memory limit exceeded" {
					t.Fatalf("Run error = %v, want memory limit exceeded", result.Err)
				}
			} else {
				var engine *EngineError
				if !errors.As(result.Err, &engine) || engine.Exit != 0 || engine.Cause != nil || engine.Diagnostics != p.Diagnostics() {
					t.Fatalf("Run error = %#v, want exit 0 EngineError with diagnostics", result.Err)
				}
			}

			p.assertReaped(t, false)
		})
	}
}

func TestClientAbortsOnInvalidFrame(t *testing.T) {
	for _, tc := range []struct {
		name string
		wire []byte
		f    frame
		want string
	}{
		{name: "unknown method", f: frame{Kind: kindCall, Call: call{Method: 255}}, want: "unknown worker method"},
		{name: "unexpected kind", f: frame{Kind: kindReply}, want: "unexpected worker frame kind"},
		{name: "garbage body", wire: []byte{0, 0, 0, 1, 0xff}, want: "decode worker frame"},
		{name: "oversize frame", wire: binary.BigEndian.AppendUint32(nil, ^uint32(0)), want: errFrameTooLarge.Error()},
		{name: "host panic", f: frame{Kind: kindCall, Call: call{Method: methodCacheGet}}, want: "host exploded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := scriptedHost{get: func(context.Context) ([]byte, bool, error) { panic("host exploded") }}
			client, p := newScriptedClient(t, ExitMemory, func(input *io.PipeReader, output *io.PipeWriter) {
				if tc.wire != nil {
					_, _ = output.Write(tc.wire)
				} else {
					_ = writeFrame(output, &tc.f, testFrameLimit)
				}

				_, _ = io.Copy(io.Discard, input)
			})
			result := client.Run(t.Context(), host, workerScript("return {}"))
			var engine *EngineError
			if !errors.As(result.Err, &engine) || !strings.Contains(errorText(engine.Cause), tc.want) || engine.Diagnostics != p.Diagnostics() {
				t.Fatalf("Run error = %#v, want EngineError with cause containing %q and diagnostics", result.Err, tc.want)
			}

			p.assertReaped(t, true)
		})
	}
}

func TestClientCancelsBlockedHostCall(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	cause := errors.New("run stopped")
	entered, returned := make(chan struct{}), make(chan struct{})
	host := scriptedHost{get: func(ctx context.Context) ([]byte, bool, error) {
		close(entered)
		<-ctx.Done()
		defer close(returned)

		return nil, false, ctx.Err()
	}}
	client, p := newScriptedClient(t, 1, func(input *io.PipeReader, output *io.PipeWriter) {
		_ = writeFrame(output, &frame{Kind: kindCall, Call: call{Method: methodCacheGet}}, testFrameLimit)
		_, _ = io.Copy(io.Discard, input)
	})
	result := make(chan sandbox.Result, 1)
	go func() { result <- client.Run(ctx, host, workerScript("return {}")) }()
	<-entered
	cancel(cause)
	if got := <-result; !errors.Is(got.Err, cause) {
		t.Fatalf("Run error = %v, want %v", got.Err, cause)
	}

	select {
	case <-returned:
	default:
		t.Error("host was still running when Run returned")
	}

	p.assertReaped(t, true)
}

func TestClientSpawnError(t *testing.T) {
	cause := errors.New("spawn unavailable")
	client := Client{Spawner: scriptedSpawner{err: cause}}
	result := client.Run(t.Context(), nil, workerScript("return {}"))
	var engine *EngineError
	if !errors.As(result.Err, &engine) || !errors.Is(engine.Cause, cause) || errorText(engine.Cause) != "start worker: spawn unavailable" {
		t.Fatalf("Run error = %v, want wrapped spawn error", result.Err)
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
