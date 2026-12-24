package update

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The install script itself, on a stand-in for UNCLI under a name of its
// own: a new version that quits, never says it's up, or can't be reached
// from paired devices when the old one could, is undone, and the previous
// one is running again (decision 0053).
func TestUpdateIsUndone(t *testing.T) {
	bin := t.TempDir()
	var builds sync.WaitGroup
	for _, mode := range []string{"installer", "good", "exited", "silent", "unreachable"} {
		builds.Go(func() {
			c := exec.Command("go", "build", "-ldflags", "-X main.mode="+mode, "-o", filepath.Join(bin, mode+".exe"), "./testdata/stub")
			if out, err := c.CombinedOutput(); err != nil {
				t.Errorf("%v: %s", err, out)
			}
		})
	}
	if builds.Wait(); t.Failed() {
		return
	}
	for i, c := range []struct {
		name, old, new string // new "": the installer fails
		why            string // "" when the new one stays
	}{
		{"works", "good", "good", ""},
		{"quits by itself", "good", "exited", BackExited},
		{"never says it's up", "good", "silent", BackSilent},
		{"can't be reached any more", "good", "unreachable", BackUnreachable},
		{"couldn't be reached before either", "unreachable", "unreachable", ""},
		{"doesn't install", "good", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			local := t.TempDir()
			dir, name := filepath.Join(local, "UNCLI", "update"), fmt.Sprintf("uncli-undo-test-%d-%d", os.Getpid(), i)
			exe := filepath.Join(local, "Programs", "UNCLI", name+".exe")
			put := func(from, to string) {
				t.Helper()
				b, err := os.ReadFile(from)
				if err == nil {
					_ = os.MkdirAll(filepath.Dir(to), 0o755)
					err = os.WriteFile(to, b, 0o755)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			put(filepath.Join(bin, c.old+".exe"), exe)
			if c.new != "" {
				put(filepath.Join(bin, c.new+".exe"), filepath.Join(local, "new.exe"))
			}
			put(filepath.Join(bin, "installer.exe"), filepath.Join(dir, "uncli-setup.exe"))
			env := append(os.Environ(), "LOCALAPPDATA="+local, "UNCLI_STUB_TARGET="+exe)
			run := func(args ...string) *exec.Cmd {
				cmd := exec.Command(args[0], args[1:]...)
				cmd.Env = env
				return cmd
			}
			old := run(exe)
			if err := old.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = run(exe, "--quit").Run()
				time.Sleep(500 * time.Millisecond) // its file is free again
			})
			for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(dir, readyFile)); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the old one never started")
				}
			}
			// The real installer quits UNCLI first; here the script finds it gone
			// a moment after it has looked at what's running.
			go func() {
				for range 200 {
					if _, err := os.Stat(filepath.Join(dir, "previous", "uncli.exe")); err == nil {
						break
					}
					time.Sleep(50 * time.Millisecond)
				}
				_ = run(exe, "--quit").Run()
				_ = old.Wait()
			}()
			script := run("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "install-build.ps1", "-Run", "-Delay", "0",
				"-Version", "9.9.9", "-Name", name, "-ReadyWait", "8", "-UpWait", "2")
			out, _ := script.CombinedOutput()
			if code := script.ProcessState.ExitCode(); (c.why == "" && code != 0) || (c.why != "" && code != 4) {
				t.Errorf("exit code %d", code)
			}
			want := c.new
			if c.why != "" || c.new == "" {
				want = c.old
			}
			got, _ := os.ReadFile(exe)
			if b, _ := os.ReadFile(filepath.Join(bin, want+".exe")); !bytes.Equal(got, b) {
				t.Errorf("the %s one isn't installed", want)
			}
			back := WentBack(dir)
			if (back == nil) != (c.why == "") || back != nil && (back.Why != c.why || back.Version != "9.9.9" || time.Since(back.At) > time.Minute) {
				t.Errorf("went back = %+v", back)
			}
			if n, _ := run("tasklist", "/FI", "IMAGENAME eq "+name+".exe", "/NH").Output(); !strings.Contains(string(n), name[:20]) {
				t.Error("nothing is running")
			}
			if t.Failed() {
				t.Logf("%s", out)
			}
		})
	}
}
