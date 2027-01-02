package statefile

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Sessions of one CLI starting together write its settings at once: none
// fails, and the file is one of them, whole.
func TestWrittenAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			for n := range 20 {
				if err := Write(path, fmt.Appendf(nil, "%02d-%02d", i, n%2), 0o644); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if b, err := os.ReadFile(path); err != nil || len(b) != 5 {
		t.Errorf("%q, %v", b, err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("its temporary file is left behind")
	}
}

// A file something else has open for a moment is written once it's closed.
func TestWaitsForAReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { f.Close() })
	if err := Write(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Errorf("it holds %q", b)
	}
}

// A folder that isn't there is said at once.
func TestNoFolder(t *testing.T) {
	start := time.Now()
	if err := Write(filepath.Join(t.TempDir(), "gone", "x"), nil, 0o644); err == nil || time.Since(start) > patience/2 {
		t.Errorf("%v after %s", err, time.Since(start))
	}
}
