package worker

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eternasuno/moon-feed/internal/rss"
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
		if _, err := readStart(input); err != nil {
			return
		}

		child(input, output)
	}()

	return &Client{Spawner: scriptedSpawner{process: p}}, p
}

func (p *scriptedProcess) Stdin() io.Writer  { return p.stdin }
func (p *scriptedProcess) Stdout() io.Reader { return p.stdout }

func (p *scriptedProcess) Kill() {
	close(p.killed)
	_ = p.stdin.Close()
	_ = p.stdout.Close()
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
		name     string
		wantFeed bool
		done     done
		want     Result
		err      string
	}{
		{
			name: "success without feed",
			done: done{XMLBytes: uint64(len("<rss>\nNews &amp; updates\n</rss>\n")), ItemCount: 1, BuiltUnixMilli: 123},
			want: Result{XML: []byte("<rss>\nNews &amp; updates\n</rss>\n"), ItemCount: 1, Built: time.UnixMilli(123).UTC()},
		},
		{
			name:     "trial with empty items",
			wantFeed: true,
			done:     done{XMLBytes: uint64(len("<rss/>")), Feed: rss.Channel{Title: "News", Items: []rss.Item{}}},
			want:     Result{XML: []byte("<rss/>"), Feed: &rss.Channel{Title: "News", Items: []rss.Item{}}, Built: time.UnixMilli(0).UTC()},
		},
		{name: "script error", done: done{Failed: true, Err: "script error"}, err: "script error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, p := newScriptedClient(t, 0, func(_ *io.PipeReader, output *io.PipeWriter) {
				if err := writeFrame(output, &frame{Kind: kindDone, Done: tc.done}, testFrameLimit); err != nil {
					t.Error(err)

					return
				}

				if len(tc.want.XML) > 0 {
					_, _ = output.Write(tc.want.XML)
				}
			})
			result := client.Run(t.Context(), nil, Start{WantFeed: tc.wantFeed})
			if errorText(result.Err) != tc.err {
				t.Fatalf("Run error = %v, want %q", result.Err, tc.err)
			}

			result.Err = nil
			if !reflect.DeepEqual(result, tc.want) {
				t.Fatalf("Run = %#v, want %#v", result, tc.want)
			}

			p.assertReaped(t, false)
		})
	}
}

func TestClientMissingDone(t *testing.T) {
	var doneWire bytes.Buffer
	if err := writeFrame(&doneWire, &frame{Kind: kindDone, Done: done{XMLBytes: 6}}, testFrameLimit); err != nil {
		t.Fatal(err)
	}

	truncated := append(bytes.Clone(doneWire.Bytes()), []byte("<rss")...)
	for _, tc := range []struct {
		name string
		wire []byte
		exit int
	}{
		{name: "clean exit"},
		{name: "watchdog at frame boundary", exit: ExitMemory},
		{name: "watchdog during body", wire: []byte{0, 0, 0, 2, 1}, exit: ExitMemory},
		{name: "watchdog after header", wire: []byte{0, 0, 0, 2}, exit: ExitMemory},
		{name: "watchdog during XML trailer", wire: truncated, exit: ExitMemory},
		{name: "watchdog before XML trailer", wire: doneWire.Bytes(), exit: ExitMemory},
		{name: "clean exit during XML trailer", wire: truncated},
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
		{name: "oversize frame", wire: binary.BigEndian.AppendUint32(nil, ^uint32(0)), want: errFrameTooLarge.Error()},
		{
			name: "oversize XML trailer",
			f:    frame{Kind: kindDone, Done: done{XMLBytes: trailerLimit(workerScript("").Limits) + 1}},
			want: errTrailerTooLarge.Error(),
		},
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

func TestClientAbortsOnOversizedStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		client, p := newScriptedClient(t, 1, func(*io.PipeReader, *io.PipeWriter) {
			t.Error("child received an oversized Start")
		})
		start := Start{Code: strings.Repeat("x", startFrameLimit+1)}
		result := client.Run(ctx, nil, start)
		if !errors.Is(result.Err, errFrameTooLarge) {
			t.Fatalf("Run error = %v, want %v", result.Err, errFrameTooLarge)
		}

		p.assertReaped(t, true)
	})
}

func TestClientAbortsOnOversizedReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		start := Start{}
		host := scriptedHost{get: func(context.Context) ([]byte, bool, error) {
			return make([]byte, frameLimit(start.Limits)+1), true, nil
		}}
		client, p := newScriptedClient(t, 1, func(input *io.PipeReader, output *io.PipeWriter) {
			if err := writeFrame(output, &frame{Kind: kindCall, Call: call{Method: methodCacheGet}}, testFrameLimit); err != nil {
				t.Error(err)
			}

			_, _ = io.Copy(io.Discard, input)
		})
		result := client.Run(ctx, host, start)
		if !errors.Is(result.Err, errFrameTooLarge) {
			t.Fatalf("Run error = %v, want %v", result.Err, errFrameTooLarge)
		}

		p.assertReaped(t, true)
	})
}

func TestClientUsesWatchdogExitWhenReplyPipeCloses(t *testing.T) {
	client, p := newScriptedClient(t, ExitMemory, func(input *io.PipeReader, output *io.PipeWriter) {
		_ = input.Close()
		if err := writeFrame(output, &frame{Kind: kindCall, Call: call{Method: methodCacheGet}}, testFrameLimit); err != nil {
			t.Error(err)
		}
	})
	host := scriptedHost{get: func(context.Context) ([]byte, bool, error) {
		return nil, false, nil
	}}
	result := client.Run(t.Context(), host, Start{})
	if errorText(result.Err) != "memory limit exceeded" {
		t.Fatalf("Run error = %v, want memory limit exceeded", result.Err)
	}

	p.assertReaped(t, false)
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
	result := make(chan Result, 1)
	go func() { result <- client.Run(ctx, host, workerScript("return {}")) }()
	select {
	case <-entered:
	case got := <-result:
		t.Fatalf("worker returned before entering the host call: %+v", got)
	}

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
