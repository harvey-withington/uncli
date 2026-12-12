package manifest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// npmManifest is an npm plugin's manifest for semver (a package with a bin
// and no dependencies), its lockfile written into dir.
func npmManifest(t *testing.T, dir, lock string) *Manifest {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, LockFile), []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(lock))
	return &Manifest{Name: "Semver", Install: Install{Pinned: "7.7.3", Binary: "semver",
		NPM: &NPM{Package: "semver", Script: "bin/semver.js", Lock: hex.EncodeToString(sum[:])}}}
}

const semverLock = `{"name":"x","lockfileVersion":3,"requires":true,"packages":{"":{"dependencies":{"semver":"7.7.3"}},
"node_modules/semver":{"version":"7.7.3","resolved":"https://registry.npmjs.org/semver/-/semver-7.7.3.tgz","bin":{"semver":"bin/semver.js"}}}}`

func TestNPMLock(t *testing.T) {
	dir := t.TempDir()
	m := npmManifest(t, dir, semverLock)
	i := NewInstaller(m, t.TempDir())
	i.PluginDir = dir
	if _, err := i.checkedLock("7.7.3"); err != nil {
		t.Fatalf("the lockfile: %v", err)
	}
	// Only the pinned version: it's what the lockfile pins.
	if _, err := i.ensureNPM(context.Background(), "7.8.0", nil); err == nil || !strings.Contains(err.Error(), "only the pinned 7.7.3") {
		t.Errorf("another version: %v", err)
	}
	// A lockfile that isn't the one the manifest names.
	_ = os.WriteFile(filepath.Join(dir, LockFile), []byte(strings.Replace(semverLock, "registry.npmjs.org", "evil.example", 1)), 0o644)
	if _, err := i.checkedLock("7.7.3"); err == nil || !strings.Contains(err.Error(), "isn't the one its manifest names") {
		t.Errorf("a changed lockfile: %v", err)
	}
	// One that pins another version of the package.
	other := strings.ReplaceAll(semverLock, `"version":"7.7.3"`, `"version":"6.0.0"`)
	i.M = npmManifest(t, dir, other)
	if _, err := i.checkedLock("7.7.3"); err == nil || !strings.Contains(err.Error(), `"6.0.0", not 7.7.3`) {
		t.Errorf("another version locked: %v", err)
	}
}

func TestNPMChecks(t *testing.T) {
	src := agyText(t)
	// The builds section, swapped for install.npm.
	start, end := strings.Index(src, "  builds:"), strings.Index(src, "\nstate:")
	if start < 0 || end < 0 {
		t.Fatal("the Antigravity manifest's install section moved")
	}
	npm := func(body string) string { return src[:start] + body + src[end:] }
	lock := strings.Repeat("a", 64)
	if _, err := Parse([]byte(npm("  npm:\n    package: \"@scope/cli\"\n    script: dist/index.js\n    lock: " + lock + "\n"))); err != nil {
		t.Fatalf("an npm plugin: %v", err)
	}
	cases := map[string]struct{ body, want string }{
		"no lock":          {"  npm:\n    package: cli\n    script: index.js\n", "install.npm.lock"},
		"a bad package":    {"  npm:\n    package: \"../cli\"\n    script: index.js\n    lock: " + lock + "\n", "isn't an npm package name"},
		"a script outside": {"  npm:\n    package: cli\n    script: ../x.js\n    lock: " + lock + "\n", "install.npm.script"},
		"builds besides": {"  npm:\n    package: cli\n    script: index.js\n    lock: " + lock + "\n" + src[start:end],
			"builds and latest aren't for it"},
	}
	for name, c := range cases {
		if _, err := Parse([]byte(npm(c.body))); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestNPMInstall installs semver with UNCLI's Node, downloaded from
// nodejs.org: it needs the network, so it runs only with UNCLI_NET_TESTS=1.
func TestNPMInstall(t *testing.T) {
	if os.Getenv("UNCLI_NET_TESTS") == "" {
		t.Skip("set UNCLI_NET_TESTS=1 to download Node and install from npm")
	}
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm makes the test's lockfile")
	}
	plugin := t.TempDir()
	mk := exec.Command("npm", "install", "--package-lock-only", "--no-audit", "--no-fund", "semver@7.7.3")
	mk.Dir = plugin
	if out, err := mk.CombinedOutput(); err != nil {
		t.Fatalf("npm: %v: %s", err, out)
	}
	lock, _ := os.ReadFile(filepath.Join(plugin, LockFile))
	m := npmManifest(t, plugin, string(lock))
	i := NewInstaller(m, t.TempDir())
	i.PluginDir, i.NodeDir = plugin, filepath.Join(t.TempDir(), "node")
	p, err := i.Ensure(context.Background(), "7.7.3", nil)
	if err != nil {
		t.Fatal(err)
	}
	a := New(m, i, "", "")
	cmd := a.AuthStatusCommand(p)
	out, err := exec.Command(cmd.Path, append(cmd.Args, "1.2.3", "-i", "minor")...).Output()
	if err != nil || strings.TrimSpace(string(out)) != "1.3.0" {
		t.Errorf("semver with UNCLI's Node: %q, %v", out, err)
	}
	if got, ok := i.Path("7.7.3"); !ok || got != p {
		t.Errorf("Path = %s, %v", got, ok)
	}
}
