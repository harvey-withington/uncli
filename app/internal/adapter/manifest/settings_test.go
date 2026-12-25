package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

const settingsCLI = `id: settings-cli
name: Settings CLI
agent: Settings
account: Settings
signin: elsewhere
protocol: acp
install:
  pinned: 1.0.0
  binary: settings
  builds:
    1.0.0:
      windows/amd64: {url: "https://example.com/settings.exe", sha256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
state: true
files:
  "{state}/whole.json": {a: 1}
settings:
  "{state}/.cli/settings.json":
    general: {autoUpdate: false}
launch:
  args: ["--acp"]
status:
  args: ["--version"]
  signedOut: "(?i)not signed in"
  signedInFiles: ["{state}/.cli/oauth.json"]
`

func settingsAdapter(t *testing.T) (*Adapter, string) {
	t.Helper()
	m, err := Parse([]byte(settingsCLI))
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	return New(m, nil, state, ""), filepath.Join(state, ".cli", "settings.json")
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// The CLI may update itself the first time it runs, which is to sign in: its
// files and settings are there by then, not only before a session.
func TestSettingsBeforeSignInAndSession(t *testing.T) {
	for name, start := range map[string]func(*Adapter) error{
		"sign-in": func(a *Adapter) error { a.LoginCommand("cli"); return nil },
		"session": func(a *Adapter) error { _, err := a.BuildCommand("cli", core.LaunchSpec{}); return err },
	} {
		t.Run(name, func(t *testing.T) {
			a, path := settingsAdapter(t)
			if err := start(a); err != nil {
				t.Fatal(err)
			}
			if g, _ := readJSON(t, path)["general"].(map[string]any); g["autoUpdate"] != false {
				t.Errorf("settings = %v", g)
			}
			if readJSON(t, filepath.Join(a.StateDir, "whole.json"))["a"] != 1.0 {
				t.Error("files weren't written")
			}
		})
	}
}

// What the CLI keeps in its settings (the sign-in chosen) stays.
func TestSettingsKeepTheCLIsOwn(t *testing.T) {
	a, path := settingsAdapter(t)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	own := `{"security":{"auth":{"selectedType":"key <a&b>"}},"general":{"vim":true,"autoUpdate":true},"big":12345678901234567890}`
	_ = os.WriteFile(path, []byte(own), 0o600)
	if err := a.prepareState(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, want := range []string{`"selectedType": "key <a&b>"`, `"vim": true`, `"autoUpdate": false`, `12345678901234567890`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}

	// Already right: left exactly as the CLI wrote it.
	own = `{"general":{"autoUpdate":false}}`
	_ = os.WriteFile(path, []byte(own), 0o600)
	if err := a.prepareState(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != own {
		t.Errorf("rewritten: %s", b)
	}

	// Not JSON: said, and left alone.
	_ = os.WriteFile(path, []byte("{ // mine"), 0o600)
	if err := a.prepareState(); err == nil || !strings.Contains(err.Error(), "Settings CLI") {
		t.Errorf("err = %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "{ // mine" {
		t.Errorf("overwritten: %s", b)
	}
}

func TestSettingsChecked(t *testing.T) {
	for name, c := range map[string][3]string{
		"outside state": {"{state}/.cli/settings.json", "C:/Users/you/settings.json", "only files in {state}"},
		"also a file":   {"{state}/.cli/settings.json", "{state}/whole.json", "files writes it whole"},
		"no state":      {"state: true\n", "", "state must be on"},
	} {
		if _, err := Parse([]byte(strings.Replace(settingsCLI, c[0], c[1], 1))); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Refused with its sign-in there (Google's personal accounts and the Gemini
// CLI): the CLI's reason, not "isn't signed in", which sends the user round
// again.
func TestSignInRefused(t *testing.T) {
	a, path := settingsAdapter(t)
	if msg := a.signInRefused("log in first"); !strings.Contains(msg, "isn't signed in") || !strings.Contains(msg, "log in first") {
		t.Error(msg)
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(filepath.Join(filepath.Dir(path), "oauth.json"), []byte("{}"), 0o600)
	if msg := a.signInRefused("This client is no longer supported."); strings.Contains(msg, "isn't signed in") || !strings.Contains(msg, "refused: This client is no longer supported. If") {
		t.Error(msg)
	}
}
