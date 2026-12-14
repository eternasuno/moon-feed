package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/eternasuno/moon-feed/internal/rss"
)

// Client runs scripts in worker processes.
type Client struct{ Spawner Spawner }

// Run executes start in a new worker and serves host until the worker exits. It returns only after
// the worker has been reaped and no goroutine uses host.
func (c *Client) Run(ctx context.Context, host ParentHost, start Start) Result {
	p, err := c.Spawner.Spawn()
	if err != nil {
		return Result{Err: &EngineError{Cause: fmt.Errorf("start worker: %w", err)}}
	}

	abort, stop := make(chan struct{}), make(chan struct{})
	supervised := make(chan bool)
	go superviseWorker(ctx, p, abort, stop, supervised)

	result, xml, localErr := serveWorker(ctx, p, host, start)
	if localErr != nil {
		close(abort)
	}

	exit, waitErr := p.Wait()
	close(stop)
	if <-supervised {
		return Result{Err: context.Cause(ctx)}
	}

	return workerResult(p, result, xml, localErr, exit, waitErr, start.WantFeed)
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
	p.Kill()
	supervised <- cancelled
}

func serveWorker(ctx context.Context, p Process, host ParentHost, start Start) (*done, []byte, error) {
	stdin, stdout := p.Stdin(), p.Stdout()
	wroteStart, err := sendWorkerFrame(stdin, &frame{Kind: kindStart, Start: start}, startFrameLimit)
	if !wroteStart {
		return nil, nil, err
	}

	return readWorkerFrames(ctx, host, stdin, stdout, frameLimit(start.Limits), trailerLimit(start.Limits))
}

func readWorkerFrames(ctx context.Context, host ParentHost, stdin io.Writer, stdout io.Reader, frameLimit, trailerLimit uint64) (*done, []byte, error) {
	for {
		f, err := readFrame(stdout, frameLimit)
		if streamEnded(err) {
			return nil, nil, nil
		}

		if err != nil {
			return nil, nil, err
		}

		switch f.Kind {
		case kindCall:
			wroteReply, err := handleWorkerCall(ctx, host, stdin, f.Call, frameLimit)
			if !wroteReply {
				return nil, nil, err
			}
		case kindLog:
			host.Log(f.Log)
		case kindDone:
			return readWorkerDone(stdout, &f.Done, trailerLimit)
		default:
			return nil, nil, fmt.Errorf("unexpected worker frame kind %d", f.Kind)
		}
	}
}

func readWorkerDone(r io.Reader, result *done, limit uint64) (*done, []byte, error) {
	if result.XMLBytes == 0 {
		return result, nil, nil
	}

	if result.XMLBytes > min(limit, math.MaxInt) {
		return nil, nil, errTrailerTooLarge
	}

	xml := make([]byte, result.XMLBytes)
	if _, err := io.ReadFull(r, xml); err != nil {
		if streamEnded(err) {
			return nil, nil, nil
		}

		return nil, nil, fmt.Errorf("read worker XML trailer: %w", err)
	}

	return result, xml, nil
}

func streamEnded(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func handleWorkerCall(ctx context.Context, host ParentHost, stdin io.Writer, req call, limit uint64) (bool, error) {
	response, err := dispatch(ctx, host, req)
	if err != nil {
		return false, err
	}

	return sendWorkerFrame(stdin, &frame{Kind: kindReply, Reply: response}, limit)
}

func sendWorkerFrame(stdin io.Writer, f *frame, limit uint64) (bool, error) {
	data, err := encodeFrame(f, limit)
	if err != nil {
		return false, err
	}

	_, writeErr := stdin.Write(data)

	return writeErr == nil, nil
}

func workerResult(p Process, result *done, xml []byte, localErr error, exit int, waitErr error, wantFeed bool) Result {
	switch {
	case localErr != nil:
		return Result{Err: &EngineError{Cause: localErr, Diagnostics: p.Diagnostics()}}
	case exit == ExitMemory:
		return Result{Err: errors.New("memory limit exceeded")}
	case result == nil || exit != 0 || waitErr != nil:
		return Result{Err: &EngineError{Exit: exit, Cause: waitErr, Diagnostics: p.Diagnostics()}}
	case result.Output:
		return Result{Err: &OutputError{Message: result.Err}}
	case result.Failed:
		return Result{Err: errors.New(result.Err)}
	}

	run := Result{XML: xml, ItemCount: result.ItemCount, Built: time.UnixMilli(result.BuiltUnixMilli).UTC()}
	if wantFeed {
		// Gob drops empty slices. Validated channels always have an items array.
		if result.Feed.Items == nil {
			result.Feed.Items = []rss.Item{}
		}

		run.Feed = &result.Feed
	}

	return run
}
