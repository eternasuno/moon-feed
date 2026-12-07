package worker

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

// Client runs scripts in worker processes.
type Client struct{ Spawner Spawner }

// Run executes start in a new worker and serves host until the worker exits. It returns only after
// the worker has been reaped and no goroutine uses host. Result.Logs is nil (host receives the lines).
func (c *Client) Run(ctx context.Context, host ParentHost, start Start) sandbox.Result {
	p, err := c.Spawner.Spawn()
	if err != nil {
		return sandbox.Result{Err: &EngineError{Cause: fmt.Errorf("start worker: %w", err)}}
	}

	abort, stop := make(chan struct{}), make(chan struct{})
	supervised := make(chan bool)
	go superviseWorker(ctx, p, abort, stop, supervised)

	result, localErr := serveWorker(ctx, p, host, start)
	if localErr != nil {
		close(abort)
	}

	exit, waitErr := p.Wait()
	close(stop)
	if <-supervised {
		return sandbox.Result{Err: context.Cause(ctx)}
	}

	return workerResult(p, result, localErr, exit, waitErr)
}

func superviseWorker(ctx context.Context, p Process, abort, stop <-chan struct{}, supervised chan<- bool) {
	select {
	case <-ctx.Done():
	case <-abort:
	case <-stop:
		if ctx.Err() == nil {
			supervised <- false

			return
		}
	}

	cancelled := ctx.Err() != nil
	_ = p.Kill()
	supervised <- cancelled
}

func serveWorker(ctx context.Context, p Process, host ParentHost, start Start) (*done, error) {
	stdin, stdout := p.Stdin(), p.Stdout()
	wroteStart := writeFrame(stdin, &frame{Kind: kindStart, Start: start}, startFrameLimit) == nil
	if !wroteStart {
		return nil, nil
	}

	return readWorkerFrames(ctx, host, stdin, stdout, frameLimit(start.Limits))
}

func readWorkerFrames(ctx context.Context, host ParentHost, stdin io.Writer, stdout io.Reader, limit uint64) (*done, error) {
	for {
		f, err := readFrame(stdout, limit)
		if streamEnded(err) {
			return nil, nil
		}

		if err != nil {
			return nil, err
		}

		switch f.Kind {
		case kindCall:
			wroteReply, err := handleWorkerCall(ctx, host, stdin, f.Call, limit)
			if !wroteReply {
				return nil, err
			}
		case kindLog:
			host.Log(f.Log)
		case kindDone:
			return &f.Done, nil
		default:
			return nil, fmt.Errorf("unexpected worker frame kind %d", f.Kind)
		}
	}
}

func streamEnded(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func handleWorkerCall(ctx context.Context, host ParentHost, stdin io.Writer, req call, limit uint64) (bool, error) {
	response, err := dispatch(ctx, host, req)
	if err != nil {
		return false, err
	}

	return writeFrame(stdin, &frame{Kind: kindReply, Reply: response}, limit) == nil, nil
}

func workerResult(p Process, result *done, localErr error, exit int, waitErr error) sandbox.Result {
	switch {
	case localErr != nil:
		return sandbox.Result{Err: &EngineError{Cause: localErr, Diagnostics: p.Diagnostics()}}
	case exit == ExitMemory:
		return sandbox.Result{Err: errors.New("memory limit exceeded")}
	case result == nil || exit != 0 || waitErr != nil:
		return sandbox.Result{Err: &EngineError{Exit: exit, Cause: waitErr, Diagnostics: p.Diagnostics()}}
	case result.Failed:
		return sandbox.Result{Err: errors.New(result.Err)}
	}

	value, err := luavalue.Decode(result.Value)
	if err != nil {
		return sandbox.Result{Err: &EngineError{Cause: err}}
	}

	return sandbox.Result{Value: value}
}
