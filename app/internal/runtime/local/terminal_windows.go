//go:build windows

package local

import (
	"errors"
	"os"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// winTerminal is a command on a Windows pseudoconsole (ConPTY).
type winTerminal struct {
	in, out *os.File
	pid     uint32
	done    chan struct{}

	mu      sync.Mutex
	console windows.Handle // 0 once closed
}

func startTerminal(cmd core.Command, cols, rows int) (Terminal, error) {
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return nil, err
	}
	var console windows.Handle
	err := windows.CreatePseudoConsole(coord(cols, rows), inR, outW, 0, &console)
	windows.CloseHandle(inR) // the pseudoconsole has its own
	windows.CloseHandle(outW)
	t := &winTerminal{in: os.NewFile(uintptr(inW), "terminal-in"), out: os.NewFile(uintptr(outR), "terminal-out"), console: console, done: make(chan struct{})}
	if err != nil {
		t.console = 0
		t.closeFiles()
		return nil, err
	}
	process, pid, err := spawnOn(console, cmd)
	if err != nil {
		t.closeConsole()
		t.closeFiles()
		return nil, err
	}
	t.pid = pid
	if j := appJob(); j != 0 { // it goes when UNCLI does
		_ = windows.AssignProcessToJobObject(j, process)
	}
	go func() {
		_, _ = windows.WaitForSingleObject(process, windows.INFINITE)
		windows.CloseHandle(process)
		close(t.done)
		t.closeConsole() // it draws what's left, then Read ends
	}()
	return t, nil
}

// spawnOn starts the command on a pseudoconsole; exec.Cmd can't.
func spawnOn(console windows.Handle, cmd core.Command) (windows.Handle, uint32, error) {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, 0, err
	}
	defer attrs.Delete()
	// The attribute's value is the handle itself, not a pointer to it.
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&console)), unsafe.Sizeof(console)); err != nil {
		return 0, 0, err
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESTDHANDLES // none: else it's given UNCLI's own
	app, err := windows.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return 0, 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{cmd.Path}, cmd.Args...)))
	if err != nil {
		return 0, 0, err
	}
	env, err := envBlock(Env(os.Environ(), cmd))
	if err != nil {
		return 0, 0, err
	}
	var pi windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcess(app, line, nil, nil, false, flags, &env[0], nil, &si.StartupInfo, &pi); err != nil {
		return 0, 0, &os.PathError{Op: "start", Path: cmd.Path, Err: err}
	}
	windows.CloseHandle(pi.Thread)
	return pi.Process, pi.ProcessId, nil
}

// envBlock is an environment as CreateProcess takes it: each entry ended by
// a NUL, and one more at the end.
func envBlock(env []string) ([]uint16, error) {
	var b strings.Builder
	for _, kv := range env {
		if strings.ContainsRune(kv, 0) {
			return nil, errors.New("an environment variable has a NUL in it")
		}
		b.WriteString(kv)
		b.WriteByte(0)
	}
	b.WriteByte(0)
	return utf16.Encode([]rune(b.String())), nil
}

func coord(cols, rows int) windows.Coord {
	return windows.Coord{X: int16(cols), Y: int16(rows)}
}

// Read ends with an error once the console is closed and drained.
func (t *winTerminal) Read(p []byte) (int, error)  { return t.out.Read(p) }
func (t *winTerminal) Write(p []byte) (int, error) { return t.in.Write(p) }
func (t *winTerminal) Done() <-chan struct{}       { return t.done }

func (t *winTerminal) Resize(cols, rows int) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.console == 0 {
		return nil
	}
	return windows.ResizePseudoConsole(t.console, coord(cols, rows))
}

func (t *winTerminal) Close() {
	select {
	case <-t.done:
	default:
		killTree(t.pid)
	}
}

// closeConsole waits for the last output to be read, so it isn't called by
// the reader.
func (t *winTerminal) closeConsole() {
	t.mu.Lock()
	c := t.console
	t.console = 0
	t.mu.Unlock()
	if c != 0 {
		windows.ClosePseudoConsole(c)
	}
	_ = t.in.Close()
}

func (t *winTerminal) closeFiles() {
	_ = t.in.Close()
	_ = t.out.Close()
}
