package manifest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// npm plugins: a CLI that ships only as an npm package (install.npm) is
// installed with UNCLI's own Node, which UNCLI downloads from nodejs.org at
// a version it pins, checked against the checksum nodejs.org publishes for
// it. The package goes into the version's folder with npm ci, every
// package as the plugin's lockfile pins it and no install scripts run; the
// lockfile itself is tied to the manifest by its sha256.

// LockFile is an npm plugin's lockfile, beside its manifest.
const LockFile = "package-lock.json"

// NodeVersion is the Node UNCLI runs npm plugins with (an LTS).
const NodeVersion = "26.15.0"

// nodeBuilds are nodejs.org's builds of NodeVersion, from its SHASUMS256.txt.
var nodeBuilds = map[string]Build{
	"windows/amd64": {URL: "https://nodejs.org/dist/v26.15.0/node-v26.15.0-win-x64.zip", SHA256: "879421a4c4fc4c77a55c8e12ac1e1dadb3c4d4a52292d89d86a853468ba97f53", Path: "node-v26.15.0-win-x64/node.exe"},
	"windows/arm64": {URL: "https://nodejs.org/dist/v26.15.0/node-v26.15.0-win-arm64.zip", SHA256: "bc314197252db356d936f0e3d9c5e6f7fe3440769d1e34360994dae99cbdf32b", Path: "node-v26.15.0-win-arm64/node.exe"},
	"linux/amd64":   {URL: "https://nodejs.org/dist/v26.15.0/node-v26.15.0-linux-x64.tar.gz", SHA256: "a531f5c08156828506cb0db029ef0ed4c4411482a2961763bcb1408ff2dbc0c0", Path: "node-v26.15.0-linux-x64/bin/node"},
	"darwin/arm64":  {URL: "https://nodejs.org/dist/v26.15.0/node-v26.15.0-darwin-arm64.tar.gz", SHA256: "6de622de10ad1bd66a25d6d5d9cef09aafc9b9985a79e83dfa0d52f0c93be406", Path: "node-v26.15.0-darwin-arm64/bin/node"},
}

// nodeInstaller is UNCLI's Node, kept as a plugin's CLI is.
func (i *Installer) nodeInstaller() *Installer {
	builds := map[string]map[string]Build{NodeVersion: nodeBuilds}
	if i.nodeBuilds != nil { // tests
		builds = map[string]map[string]Build{NodeVersion: i.nodeBuilds}
	}
	n := &Installer{M: &Manifest{Name: "Node.js", Install: Install{Pinned: NodeVersion, Binary: "node", Builds: builds}},
		Dir: i.NodeDir, GOOS: i.GOOS, GOARCH: i.GOARCH, Client: i.Client}
	return n
}

// NodePath is UNCLI's Node, if it's there.
func (i *Installer) NodePath() (string, bool) {
	if i.NodeDir == "" {
		return "", false
	}
	return i.nodeInstaller().Path(NodeVersion)
}

// npmScript is where an npm plugin's program lands in the version's folder.
func npmScript(n *NPM) string { return "node_modules/" + n.Package + "/" + n.Script }

// ensureNPM installs an npm plugin's CLI at version (only the pinned one:
// it's what the lockfile pins).
func (i *Installer) ensureNPM(ctx context.Context, version string, progress func(done, total int64)) (string, error) {
	n := i.M.Install.NPM
	if version != i.M.Install.Pinned {
		return "", fmt.Errorf("%s %s can't be installed: only the pinned %s can", i.M.Name, version, i.M.Install.Pinned)
	}
	lock, err := i.checkedLock(version)
	if err != nil {
		return "", err
	}
	if i.NodeDir == "" {
		return "", errors.New("no folder for UNCLI's Node")
	}
	node, err := i.nodeInstaller().Ensure(ctx, NodeVersion, progress)
	if err != nil {
		return "", fmt.Errorf("Node.js: %w", err)
	}
	if err := os.MkdirAll(i.Dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(i.Dir, "npm-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	pkg, _ := json.Marshal(map[string]any{"private": true, "dependencies": map[string]string{n.Package: version}})
	if err := os.WriteFile(filepath.Join(tmp, "package.json"), pkg, 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(tmp, LockFile), lock, 0o644); err != nil {
		return "", err
	}
	if err := i.npm(ctx, node, tmp, "ci", "--ignore-scripts", "--omit=dev", "--no-audit", "--no-fund"); err != nil {
		return "", err
	}
	script := npmScript(n)
	if st, err := os.Stat(filepath.Join(tmp, filepath.FromSlash(script))); err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s has no %s", n.Package, n.Script)
	}
	if err := os.WriteFile(filepath.Join(tmp, programFile), []byte(script), 0o644); err != nil {
		return "", err
	}
	dir := filepath.Join(i.Dir, version)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.FromSlash(script)), nil
}

// checkedLock is the plugin's lockfile, once it matches the manifest's
// sha256 and pins the package at version.
func (i *Installer) checkedLock(version string) ([]byte, error) {
	n := i.M.Install.NPM
	if i.PluginDir == "" {
		return nil, errors.New("the plugin's folder isn't known")
	}
	b, err := os.ReadFile(filepath.Join(i.PluginDir, LockFile))
	if err != nil {
		return nil, fmt.Errorf("the plugin's %s: %w", LockFile, err)
	}
	if sum := sha256.Sum256(b); !strings.EqualFold(hex.EncodeToString(sum[:]), n.Lock) {
		return nil, fmt.Errorf("the plugin's %s isn't the one its manifest names", LockFile)
	}
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return nil, fmt.Errorf("the plugin's %s: %w", LockFile, err)
	}
	if got := lock.Packages["node_modules/"+n.Package].Version; got != version {
		return nil, fmt.Errorf("the plugin's %s has %s %q, not %s", LockFile, n.Package, got, version)
	}
	return b, nil
}

// npm runs UNCLI's Node's npm in dir, with its own cache.
func (i *Installer) npm(ctx context.Context, node, dir string, args ...string) error {
	cli := filepath.Join(filepath.Dir(node), "node_modules", "npm", "bin", "npm-cli.js")
	if runtime.GOOS != "windows" {
		cli = filepath.Join(filepath.Dir(node), "..", "lib", "node_modules", "npm", "bin", "npm-cli.js")
	}
	cmd := exec.CommandContext(ctx, node, append([]string{cli}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+NodeEnvPath(node), "npm_config_cache="+filepath.Join(i.NodeDir, "npm-cache"),
		"npm_config_update_notifier=false")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = io.Discard, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("npm %s: %v: %s", args[0], err, lastLines(out.String(), 5))
	}
	return nil
}

// NodeEnvPath is PATH with UNCLI's Node first, for what an npm plugin's
// CLI starts itself.
func NodeEnvPath(node string) string {
	return filepath.Dir(node) + string(os.PathListSeparator) + os.Getenv("PATH")
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
