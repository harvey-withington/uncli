// A stand-in for UNCLI and its installer, for the install script's test.
// How it behaves is built in (-X main.mode), as a version's is.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

var mode string

func main() {
	local := os.Getenv("LOCALAPPDATA")
	if mode == "installer" { // puts new.exe where the script's test says
		in, err := os.Open(filepath.Join(local, "new.exe"))
		if err != nil {
			os.Exit(1)
		}
		var out *os.File
		for range 100 { // the old one is quitting
			if out, err = os.Create(os.Getenv("UNCLI_STUB_TARGET")); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err != nil {
			os.Exit(1)
		}
		if _, err := io.Copy(out, in); err != nil || out.Close() != nil {
			os.Exit(1)
		}
		return
	}
	quit := filepath.Join(local, "quit")
	if len(os.Args) > 1 && os.Args[1] == "--quit" {
		_ = os.WriteFile(quit, nil, 0o600)
		return
	}
	_ = os.Remove(quit)
	switch mode {
	case "exited":
		return
	case "good", "unreachable":
		_ = os.WriteFile(filepath.Join(local, "UNCLI", "update", "ready.json"),
			fmt.Appendf(nil, `{"pid":%d,"reachable":%t}`, os.Getpid(), mode == "good"), 0o600)
	}
	for range 600 { // never left behind: a minute at most
		if _, err := os.Stat(quit); err == nil {
			_ = os.Remove(quit)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
