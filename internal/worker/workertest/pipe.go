// Package workertest provides in-process worker helpers for tests.
package workertest

import (
	"context"
	"io"
	"sync/atomic"

	"github.com/eternasuno/moon-feed/internal/worker"
)

// PipeSpawner runs worker.Serve in a goroutine of the current process for tests.
// It cannot stop a CPU-only Lua loop.
type PipeSpawner struct{ Deps worker.ServeDeps }

// Spawn starts a worker connected to the caller by in-memory pipes.
func (s PipeSpawner) Spawn() (worker.Process, error) {
	input, stdin := io.Pipe()
	stdout, output := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	p := &pipeProcess{
		stdin: stdin, stdout: stdout, input: input, output: output,
		cancel: cancel, exited: make(chan struct{}),
	}
	go p.serve(ctx, s.Deps)

	return p, nil
}

type pipeProcess struct {
	stdin  *io.PipeWriter
	stdout *io.PipeReader
	input  *io.PipeReader
	output *io.PipeWriter
	cancel context.CancelFunc
	exited chan struct{}
	killed atomic.Bool
	err    error
}

func (p *pipeProcess) serve(ctx context.Context, deps worker.ServeDeps) {
	defer close(p.exited)
	defer p.cancel()

	p.err = worker.Serve(ctx, deps, p.input, p.output)
	_ = p.output.Close()
	_ = p.input.Close()
}

func (p *pipeProcess) Stdin() io.Writer  { return p.stdin }
func (p *pipeProcess) Stdout() io.Reader { return p.stdout }

func (p *pipeProcess) Kill() error {
	p.killed.Store(true)
	p.cancel()
	_ = p.input.Close()
	_ = p.output.Close()

	return nil
}

func (p *pipeProcess) Wait() (int, error) {
	<-p.exited
	failed := p.killed.Load() || p.err != nil
	if failed {
		return 1, nil
	}

	return 0, nil
}

func (p *pipeProcess) Diagnostics() string {
	if p.err == nil {
		return ""
	}

	return p.err.Error()
}
