package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMarkReady(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "update")
	for _, reachable := range []bool{false, true} { // the second replaces the first
		if err := MarkReady(dir, reachable); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(dir, readyFile))
		var r Ready
		if err := json.Unmarshal(b, &r); err != nil || r.PID != os.Getpid() || r.Reachable != reachable {
			t.Errorf("%s: %+v, %v", b, r, err)
		}
	}
}

func TestWentBack(t *testing.T) {
	dir := t.TempDir()
	if b := WentBack(dir); b != nil {
		t.Errorf("nothing went back, but got %+v", b)
	}
	file := filepath.Join(dir, "went-back.json")
	_ = os.WriteFile(file, []byte(`{"version":"1.2.3","why":"silent","at":"2026-12-25T10:00:00Z"}`), 0o600)
	if b := WentBack(dir); b == nil || b.Version != "1.2.3" || b.Why != BackSilent || b.At.IsZero() {
		t.Errorf("went back = %+v", b)
	}
	_ = os.WriteFile(file, []byte(`{`), 0o600)
	if b := WentBack(dir); b != nil {
		t.Errorf("a broken file gave %+v", b)
	}
}
