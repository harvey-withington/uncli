// Package binseal keeps a CLI binary UNCLI installed from changing under
// it. A CLI can replace itself (the Antigravity CLI updated its pinned
// 1.5.23 in place to 1.6.1, which lets tool calls past a failed hook), so
// a binary is sealed when it's installed: its size, time and SHA-512 kept
// beside it. Before it runs, Intact checks the seal: a stat while the
// file is as it was, its checksum again when it isn't.
package binseal

import (
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"strings"
)

type seal struct {
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"` // Unix nanoseconds
	SHA512  string `json:"sha512"`
}

func sealPath(bin string) string { return bin + ".sealed" }

// Sum is a file's SHA-512, in hex.
func Sum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha512.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Seal records the binary as it is now.
func Seal(bin string) error {
	sum, err := Sum(bin)
	if err != nil {
		return err
	}
	return write(bin, sum)
}

func write(bin, sum string) error {
	st, err := os.Stat(bin)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(seal{Size: st.Size(), ModTime: st.ModTime().UnixNano(), SHA512: sum})
	tmp := sealPath(bin) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, sealPath(bin))
}

// Intact reports whether bin is a file whose contents are what was sealed.
// A binary installed before UNCLI sealed them has no seal: it's sealed now
// if it matches known (the SHA-512 UNCLI has for its version), or, with no
// known checksum, trusted as it is this once.
func Intact(bin, known string) bool {
	st, err := os.Stat(bin)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	var s seal
	raw, err := os.ReadFile(sealPath(bin))
	sealed := err == nil && json.Unmarshal(raw, &s) == nil && s.SHA512 != ""
	if sealed && s.Size == st.Size() && s.ModTime == st.ModTime().UnixNano() {
		return true
	}
	sum, err := Sum(bin)
	if err != nil {
		return false
	}
	want := known
	if sealed {
		want = s.SHA512
	}
	if want != "" && !strings.EqualFold(sum, want) {
		return false
	}
	// Unchanged inside (a copy or touch moved its time), or sealed now.
	_ = write(bin, sum)
	return true
}

// Replace moves a checked download into place as bin, over a binary that
// changed, and seals it.
func Replace(download, bin string) error {
	_ = os.Remove(bin)
	if err := os.Rename(download, bin); err != nil {
		return err
	}
	return Seal(bin)
}
