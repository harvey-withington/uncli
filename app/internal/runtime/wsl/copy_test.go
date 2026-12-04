package wsl

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A copy's name is its profile's with a dot and a hash of the session, so
// it's never a profile's own; the copy is the snapshot imported with its
// disk in a folder of its own, and the default distro is put back.
func TestCopyDistro(t *testing.T) {
	name := CopyName("go-dev", "0b5c-session")
	if !strings.HasPrefix(name, "uncli-go-dev.") || name != CopyName("go-dev", "0b5c-session") || name == CopyName("go-dev", "another") {
		t.Fatalf("name = %s", name)
	}
	if !IsCopy(name) || IsCopy(DistroName("go-dev")) || IsCopy("Ubuntu-24.04") || ValidProfile(strings.TrimPrefix(name, "uncli-")) {
		t.Error("a copy's name must be told from a profile's")
	}
	dir := t.TempDir()
	snap := filepath.Join(dir, "snapshots", "go-dev.tar")
	f := &fake{answer: func(args []string) (string, error) {
		if args[0] == "--export" {
			return "", os.WriteFile(args[2], []byte("exported"), 0o644)
		}
		return "", nil
	}}
	// The snapshot is WSL's own export of the stopped distro.
	if err := snapshot(context.Background(), "uncli-go-dev", snap, f.run); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(snap); string(b) != "exported" || len(f.calls) != 2 || !slices.Equal(f.calls[0], []string{"--terminate", "uncli-go-dev"}) || !slices.Equal(f.calls[1], []string{"--export", "uncli-go-dev", snap + ".part"}) {
		t.Errorf("snapshot = %q, calls %q", b, f.calls)
	}

	f.calls = nil
	to := filepath.Join(dir, "copies", name)
	if err := copyDistro(context.Background(), name, snap, to, f.run, func() string { return "Ubuntu" }); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || !slices.Equal(f.calls[0], []string{"--import", name, to, snap, "--version", "2"}) || !slices.Equal(f.calls[1], []string{"--set-default", "Ubuntu"}) {
		t.Errorf("calls = %q", f.calls)
	}
	if err := copyDistro(context.Background(), "uncli-go-dev", snap, to, f.run, func() string { return "" }); err == nil {
		t.Error("a profile's own name should be refused")
	}
	if err := copyDistro(context.Background(), CopyName("go-dev", "x"), filepath.Join(dir, "none.tar"), filepath.Join(dir, "copies", "x"), f.run, func() string { return "" }); err == nil {
		t.Error("no snapshot should be an error")
	}

	f.answer = func([]string) (string, error) { return "Ubuntu\r\n" + name + "\r\n", nil }
	if ok, err := exists(context.Background(), name, f.run); !ok || err != nil {
		t.Errorf("exists = %v, %v", ok, err)
	}
	if ok, _ := exists(context.Background(), "uncli-go-dev", f.run); ok {
		t.Error("a distro WSL doesn't list exists")
	}
}
