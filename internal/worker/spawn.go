package worker

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// ExecSpawner starts a worker using the current executable.
type ExecSpawner struct {
	// Args are the worker arguments; nil means ["worker"]. Native process tests use other values.
	Args []string
}

// Spawn starts the worker with only the environment required by the operating system.
func (s ExecSpawner) Spawn() (Process, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}

	args := s.Args
	if args == nil {
		args = []string{"worker"}
	}

	cmd := exec.Command(executable, args...) // #nosec G204 -- Run our own executable with arguments set by code.
	cmd.Env = []string{}
	if runtime.GOOS == "windows" {
		cmd.Env = append(cmd.Env, "SYSTEMROOT="+os.Getenv("SYSTEMROOT"))
	}

	p := &execProcess{cmd: cmd}
	cmd.Stderr = &p.stderr
	cmd.WaitDelay = 2 * time.Second
	p.stdin, err = cmd.StdinPipe()
	if err != nil {
		return nil, err
	}

	p.stdout, err = cmd.StdoutPipe()
	if err != nil {
		_ = p.stdin.Close()

		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	return p, nil
}

type execProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr diagnosticTail
}

func (p *execProcess) Stdin() io.Writer  { return p.stdin }
func (p *execProcess) Stdout() io.Reader { return p.stdout }

func (p *execProcess) Kill() error {
	err := p.cmd.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}

	return err
}

func (p *execProcess) Wait() (int, error) {
	err := p.cmd.Wait()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		err = nil
	}

	return p.cmd.ProcessState.ExitCode(), err
}

func (p *execProcess) Diagnostics() string {
	p.stderr.mu.Lock()
	defer p.stderr.mu.Unlock()

	return string(p.stderr.buf[:p.stderr.size])
}

const diagnosticLimit = 8 << 10

type diagnosticTail struct {
	mu   sync.Mutex
	buf  [diagnosticLimit]byte
	size int
}

func (d *diagnosticTail) Write(data []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if len(data) >= len(d.buf) {
		d.size = copy(d.buf[:], data[len(data)-len(d.buf):])
	} else {
		drop := max(0, d.size+len(data)-len(d.buf))
		kept := copy(d.buf[:], d.buf[drop:d.size])
		d.size = kept + copy(d.buf[kept:], data)
	}

	return len(data), nil
}
