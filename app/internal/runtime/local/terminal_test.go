package local

import (
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
)

func shell(script string) core.Command {
	if runtime.GOOS == "windows" {
		return core.Command{Path: os.Getenv("ComSpec"), Args: []string{"/d", "/v:on", "/c", script}, Env: map[string]string{"UNCLI_SAYS": "héllo"}}
	}
	return core.Command{Path: "/bin/sh", Args: []string{"-c", script}, Env: map[string]string{"UNCLI_SAYS": "héllo"}}
}

// all reads a terminal to its end, or fails after a while.
func all(t *testing.T, term Terminal) string {
	t.Helper()
	out := make(chan string, 1)
	go func() { b, _ := io.ReadAll(term); out <- string(b) }()
	select {
	case s := <-out:
		return s
	case <-time.After(20 * time.Second):
		term.Close()
		t.Fatal("the terminal never ended")
		return ""
	}
}

// A command in a terminal gets a terminal, its environment and what's
// typed, and Read ends when it does.
func TestTerminal(t *testing.T) {
	script := `[ -t 0 ] && [ -t 1 ] && echo tty; echo $UNCLI_SAYS; read x; echo "got $x"`
	if runtime.GOOS == "windows" {
		script = `mode con >nul && echo tty& echo %UNCLI_SAYS%& set /p x=& echo got !x!`
	}
	term, err := StartTerminal(shell(script), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	if err := term.Resize(60, 20); err != nil {
		t.Error(err)
	}
	if _, err := io.WriteString(term, "typed\r"); err != nil {
		t.Fatal(err)
	}
	got := all(t, term)
	for _, want := range []string{"tty", "héllo", "got typed"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	select {
	case <-term.Done():
	case <-time.After(5 * time.Second):
		t.Error("not done")
	}
}

func TestTerminalClose(t *testing.T) {
	script := "sleep 60"
	if runtime.GOOS == "windows" {
		script = "ping -n 60 127.0.0.1 >nul"
	}
	term, err := StartTerminal(shell(script), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	go func() { time.Sleep(300 * time.Millisecond); term.Close() }()
	all(t, term)
	if _, err := StartTerminal(core.Command{Path: "no-such-cli"}, 80, 24); err == nil {
		t.Error("a missing CLI started")
	}
}
