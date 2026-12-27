package session

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A session's uncommitted files are counted while someone looks at it, and
// again as soon as it's opened again.
func TestUncommittedFilesAreCountedWhileShown(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	h := newHarness(t, "single-turn")
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	add := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	add("a.txt")
	v, err := h.m.Create("code", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	wait := func(want int) {
		t.Helper()
		got := -1
		for range 100 {
			s, _ := h.m.get(v.ID)
			if g := s.View().Git; g != nil {
				if got = g.Changed; got == want {
					return
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("changed = %d, want %d", got, want)
	}
	wait(0) // not shown: not counted
	h.m.Focus(v.ID)
	wait(1)
	h.m.Focus("")
	add("b.txt")
	h.m.Showing("phone", v.ID)
	wait(2)
	// The list says which, and is cut short; the count isn't.
	s, _ := h.m.get(v.ID)
	if fs := s.View().Git.Files; len(fs) != 2 || fs[1].Path != "b.txt" || fs[1].How != "write" {
		t.Errorf("files = %v", fs)
	}
	for i := range uncommittedListed {
		add(fmt.Sprintf("c%02d.txt", i))
	}
	s.recount()
	wait(uncommittedListed + 2)
	if fs := s.View().Git.Files; len(fs) != uncommittedListed {
		t.Errorf("%d files listed, want %d", len(fs), uncommittedListed)
	}
	h.m.Showing("phone", "")
	for range 100 { // nobody's looking: the counting ends
		h.m.mu.Lock()
		on := h.m.counting
		h.m.mu.Unlock()
		if !on {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("still counting with no session shown")
}
