//go:build !windows

package local

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"

	"github.com/creack/pty"

	"github.com/harvey-withington/uncli/app/internal/core"
)

type unixTerminal struct {
	f    *os.File
	pid  int
	done chan struct{}
}

func startTerminal(cmd core.Command, cols, rows int) (Terminal, error) {
	c := exec.Command(cmd.Path, cmd.Args...)
	c.Env = Env(os.Environ(), cmd)
	// A session of its own (setsid), so its whole group can be stopped.
	f, err := pty.StartWithSize(c, size(cols, rows))
	if err != nil {
		return nil, err
	}
	t := &unixTerminal{f: f, pid: c.Process.Pid, done: make(chan struct{})}
	go func() { _ = c.Wait(); close(t.done) }()
	return t, nil
}

func size(cols, rows int) *pty.Winsize {
	return &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}
}

// Read: Linux says EIO, not EOF, once the command has gone.
func (t *unixTerminal) Read(p []byte) (int, error) {
	n, err := t.f.Read(p)
	if err != nil && errors.Is(err, syscall.EIO) {
		err = io.EOF
	}
	return n, err
}

func (t *unixTerminal) Write(p []byte) (int, error) { return t.f.Write(p) }
func (t *unixTerminal) Resize(cols, rows int) error { return pty.Setsize(t.f, size(cols, rows)) }
func (t *unixTerminal) Done() <-chan struct{}       { return t.done }

func (t *unixTerminal) Close() {
	select {
	case <-t.done:
	default:
		_ = syscall.Kill(-t.pid, syscall.SIGKILL)
	}
	_ = t.f.Close()
}
