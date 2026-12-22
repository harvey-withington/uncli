package binseal

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIntact(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "cli.exe")
	if Intact(bin, "") {
		t.Error("a missing binary is intact")
	}
	if err := os.WriteFile(bin, []byte("v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Seal(bin); err != nil {
		t.Fatal(err)
	}
	if !Intact(bin, "") {
		t.Error("a sealed binary isn't intact")
	}
	// Touched but the same inside: still intact, sealed again.
	later := time.Now().Add(time.Hour)
	_ = os.Chtimes(bin, later, later)
	if !Intact(bin, "") {
		t.Error("a touched binary isn't intact")
	}
	// Replaced (the CLI updating itself): not intact, whatever is known.
	_ = os.WriteFile(bin, []byte("v2, longer"), 0o755)
	v2, _ := Sum(bin)
	if Intact(bin, v2) {
		t.Error("a replaced binary is intact")
	}
}

func TestIntactUnsealed(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "cli.exe")
	_ = os.WriteFile(bin, []byte("v1"), 0o755)
	v1, _ := Sum(bin)
	// Known to be something else: not intact, and not sealed as it is.
	if Intact(bin, "00") {
		t.Error("an unsealed binary unlike its known checksum is intact")
	}
	if _, err := os.Stat(bin + ".sealed"); err == nil {
		t.Error("sealed a binary that didn't match")
	}
	// Known and matching, or with nothing known: sealed from now on.
	if !Intact(bin, v1) {
		t.Error("an unsealed binary matching its checksum isn't intact")
	}
	_ = os.WriteFile(bin, []byte("v2, longer"), 0o755)
	if Intact(bin, "") {
		t.Error("a binary changed after it was sealed is intact")
	}
}
