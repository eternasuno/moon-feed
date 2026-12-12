package worker

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// ExecSpawner starts a worker using the current executable.
type ExecSpawner struct {
	// Subcommand defaults to "worker". Native process tests use other values.
	Subcommand string
}

// Spawn starts the worker with only the environment required by the operating system.
func (s ExecSpawner) Spawn() (Process, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}

	subcommand := s.Subcommand
	if subcommand == "" {
		subcommand = "worker"
	}

	cmd := exec.Command(executable, subcommand) // #nosec G204 -- Run our own executable with a subcommand set by code.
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

func (p *execProcess) Kill() {
	_ = p.cmd.Process.Kill()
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
	return string(p.stderr.buf[:p.stderr.size])
}

const diagnosticLimit = 8 << 10

// Cmd.Wait joins the stderr copier before Diagnostics reads the tail.
type diagnosticTail struct {
	buf  [diagnosticLimit]byte
	size int
}

func (d *diagnosticTail) Write(data []byte) (int, error) {
	if len(data) >= len(d.buf) {
		d.size = copy(d.buf[:], data[len(data)-len(d.buf):])
	} else {
		drop := d.size + len(data) - len(d.buf)
		if drop > 0 {
			d.size = copy(d.buf[:], d.buf[drop:d.size])
		}

		d.size += copy(d.buf[d.size:], data)
	}

	return len(data), nil
}
