package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A CLI that can't say whether it's signed in (Gemini): signed in only once
// its sign-in has left one of the files named.
func TestSignedInFiles(t *testing.T) {
	src := `id: files-cli
name: Files CLI
agent: Files
account: Files
signin: elsewhere
protocol: acp
install:
  pinned: 1.0.0
  binary: files
  builds:
    1.0.0:
      windows/amd64: {url: "https://example.com/files.exe", sha256: "` + strings.Repeat("a", 64) + `"}
state: true
launch:
  args: ["--acp"]
status:
  args: ["--version"]
  signedOut: "(?i)not signed in"
  signedInFiles: ["{state}/.files/oauth.json", "{state}/.files/.env"]
`
	m, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	a := New(m, nil, state, "")
	if info, _ := a.ParseAuthStatus([]byte("1.0.0")); info.LoggedIn {
		t.Error("signed in with none of its files")
	}
	_ = os.MkdirAll(filepath.Join(state, ".files"), 0o755)
	_ = os.WriteFile(filepath.Join(state, ".files", ".env"), []byte("KEY=x"), 0o600)
	if info, _ := a.ParseAuthStatus([]byte("1.0.0")); !info.LoggedIn {
		t.Error("not signed in with one of its files there")
	}
	if info, _ := a.ParseAuthStatus([]byte("not signed in")); info.LoggedIn {
		t.Error("signed in though its output says it isn't")
	}

	// Only files in its own state folder.
	bad := strings.Replace(src, "{state}/.files/.env", "C:/Users/you/.files/.env", 1)
	if _, err := Parse([]byte(bad)); err == nil || !strings.Contains(err.Error(), "signedInFiles") {
		t.Errorf("a file outside {state}: %v", err)
	}
}
