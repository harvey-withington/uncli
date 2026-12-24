package wsl

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// fake is wsl.exe: it records each call and answers from a table keyed by
// the call's first words.
type fake struct {
	calls  [][]string
	stdins []string
	answer func(args []string) (string, error)
}

func (f *fake) run(_ context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	f.calls = append(f.calls, args)
	in := ""
	if stdin != nil {
		b, _ := io.ReadAll(stdin)
		in = string(b)
	}
	f.stdins = append(f.stdins, in)
	if f.answer == nil {
		return nil, nil
	}
	out, err := f.answer(args)
	return []byte(out), err
}

func (f *fake) has(words ...string) bool {
	for _, c := range f.calls {
		if len(c) >= len(words) && slices.Equal(c[:len(words)], words) {
			return true
		}
	}
	return false
}

func TestCommandUsesExecAndOnlyListedEnv(t *testing.T) {
	r := &Runtime{Distro: "uncli-dev"}
	cmd := r.command(core.Command{Path: "/opt/uncli/some/1.0.0/some", Args: []string{"-p", "--append-system-prompt", "say $HOME; id"},
		Env: map[string]string{"FOO": "1"}, EnvDrop: []string{"CLAUDE"}}, "/workspace/x-1234")
	if cmd.Path != Exe {
		t.Fatalf("path = %s", cmd.Path)
	}
	want := []string{"--distribution", "uncli-dev", "--user", "uncli", "--cd", "/workspace/x-1234", "--exec", "/opt/uncli/some/1.0.0/some", "-p", "--append-system-prompt", "say $HOME; id"}
	if !slices.Equal(cmd.Args, want) {
		t.Errorf("args = %q", cmd.Args)
	}
	if slices.Contains(cmd.Args, "--") {
		t.Error("a plain -- hands the line to a shell")
	}
	if cmd.Env["WSLENV"] != "FOO:NODE_EXTRA_CA_CERTS" || cmd.Env["WSL_UTF8"] != "1" || cmd.Env[CAEnv] != CABundle {
		t.Errorf("env = %v", cmd.Env)
	}
}

func TestStartNeedsASignIn(t *testing.T) {
	f := &fake{}
	g := (&Runtime{Distro: "uncli-dev", run: f.run}).Guest(CLI{SignIn: func() (map[string]string, error) { return nil, ErrNoToken }})
	if _, err := g.Start(context.Background(), core.Command{}, ""); !errors.Is(err, ErrNoToken) || len(f.calls) != 0 {
		t.Errorf("err = %v, calls = %q", err, f.calls)
	}
}

// A provider's CLI is UNCLI's own copy on Windows, shown read-only at a
// place of its own for each provider and version.
func TestGuestRunsTheSharedCopy(t *testing.T) {
	f := &fake{}
	r := &Runtime{Distro: "uncli-dev", run: f.run, keeper: held{}}
	dir := filepath.Join(t.TempDir(), "1.2.3")
	g := r.Guest(CLI{Provider: "some", Dir: dir, Program: "bin/some"})
	if g.CLI.Path() != "/opt/uncli/some/1.2.3/bin/some" {
		t.Errorf("path = %s", g.CLI.Path())
	}
	cmd, err := g.Command(context.Background(), core.Command{Path: g.CLI.Path(), Args: []string{"login"}})
	if err != nil || !slices.Equal(cmd.Args, []string{"--distribution", "uncli-dev", "--user", User, "--cd", Home, "--exec", g.CLI.Path(), "login"}) {
		t.Errorf("command = %q, %v", cmd.Args, err)
	}
	if ms := r.Mounts(); len(ms) != 1 || ms[0].Source != dir || ms[0].Target != "/opt/uncli/some/1.2.3" || ms[0].Access != ReadOnly {
		t.Errorf("mounts = %+v", ms)
	}
}

func TestMountPointsAndPathsBack(t *testing.T) {
	a := MountPoint(`S:\Local\Code\My Project`)
	b := MountPoint(`D:\Other\My Project`)
	if !strings.HasPrefix(a, "/workspace/my-project-") || a == b {
		t.Errorf("mount points %s, %s", a, b)
	}
	if MountPoint(`s:\local\code\my project\`) != a {
		t.Error("the same folder gets one place whatever its case or trailing slash")
	}
	if p, ok := HostPath(`S:\Local\Code\My Project`, a+"/src/main.go"); !ok || p != filepath.Join(`S:\Local\Code\My Project`, "src", "main.go") {
		t.Errorf("host path = %q %v", p, ok)
	}
	if _, ok := HostPath(`S:\Local\Code\My Project`, "/etc/passwd"); ok {
		t.Error("a path outside the folder has no Windows path")
	}
	if !strings.HasPrefix(MountPoint(`C:\`), "/workspace/folder-") {
		t.Errorf("drive root = %s", MountPoint(`C:\`))
	}
}

func TestSetupScript(t *testing.T) {
	s, err := setupScript(Alpine, []string{"go", "nodejs"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"apk add --no-cache libgcc libstdc++ bash git util-linux-misc ca-certificates go nodejs", "adduser -D -h /home/uncli -s /bin/bash", "[automount]\nenabled = false", "[interop]\nenabled = false", `command = "echo 0 > /proc/sys/fs/binfmt_misc/WSLInterop; grep -oE ' (/mnt/wslg|/tmp/.X11-unix)[^ ]* ' /proc/self/mountinfo | sort -r | while read m; do umount -l $m; done"`} {
		if !strings.Contains(s, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	for _, sys := range []string{Alpine, Ubuntu} {
		if _, err := setupScript(sys, []string{"go; rm -rf /"}); err == nil {
			t.Errorf("%s: a package name can't carry a command", sys)
		}
	}
	u, err := setupScript(Ubuntu, []string{"golang-go"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"apt-get install -y -qq --no-install-recommends bash git bsdutils ca-certificates iproute2 iptables golang-go", "useradd -m -d /home/uncli -s /bin/bash uncli", "-perm -4000 -exec chmod u-s", wslConf} {
		if !strings.Contains(u, want) {
			t.Errorf("Ubuntu's script lacks %q", want)
		}
	}
	if strings.Contains(u, "apk ") || strings.Contains(s, "apt-get") {
		t.Error("a system was given the other's package manager")
	}
}

// Alpine containers built when the CLI was copied into each one aren't told
// to rebuild. When this fails, Alpine's setup has changed: those containers
// need the rebuild, so alpineWithCLI and alpineSince go.
func TestSetupOfEarlierContainers(t *testing.T) {
	if v := SetupVersion(Alpine); v != alpineSince {
		t.Errorf("Alpine's setup version is now %s", v)
	}
	if !SetupCurrent(Alpine, "d8ff02aefad28519") || SetupCurrent(Ubuntu, "d8ff02aefad28519") || SetupCurrent(Alpine, "other") || !SetupCurrent(Ubuntu, SetupVersion(Ubuntu)) {
		t.Error("the wrong containers are told to rebuild")
	}
	if SetupVersion(Ubuntu) == SetupVersion(Alpine) {
		t.Error("both systems have one setup version")
	}
}

func TestLockedDown(t *testing.T) {
	if err := lockedDown("uncli\ndisabled\n1\n0\n", 1); err != nil {
		t.Error(err)
	}
	// The last two: no answer about WSL's GUI bridge, and it still mounted
	// (windows on the desktop).
	for _, bad := range []string{"root\ndisabled\n1\n0", "uncli\nenabled\n1\n0", "uncli\ndisabled\n3\n0", "uncli", "uncli\ndisabled\n1", "uncli\ndisabled\n1\n5"} {
		if lockedDown(bad, 1) == nil {
			t.Errorf("%q passed", bad)
		}
	}
}

func TestStatus(t *testing.T) {
	f := &fake{answer: func(a []string) (string, error) {
		switch a[0] {
		case "--version":
			return "WSL version: 3.0.1.0\r\nKernel version: 6.18.40.1-1\r\n", nil
		case "--list":
			return "Ubuntu\r\nuncli-dev\r\nuncli-go\r\n", nil
		}
		return "", nil
	}}
	s, err := checkStatus(context.Background(), f.run)
	if err != nil || !s.Installed || s.Version != "3.0.1.0" || s.Kernel != "6.18.40.1-1" || !slices.Equal(s.Distros, []string{"uncli-dev", "uncli-go"}) {
		t.Errorf("status = %+v, %v", s, err)
	}
	none := &fake{answer: func([]string) (string, error) { return "", errors.New("not installed") }}
	if s, _ := checkStatus(context.Background(), none.run); s.Installed {
		t.Error("a failing wsl.exe means not installed")
	}
}

func spec(t *testing.T) Spec {
	dir := t.TempDir()
	root := filepath.Join(dir, "root.tar.gz")
	writeRootFS(t, root, map[string]string{"./etc/hostname": "localhost\n", "./etc/wsl.conf": "[automount]\nenabled = true\n"})
	return Spec{Name: "uncli-dev", Dir: filepath.Join(dir, "disk"), System: Alpine, RootFS: root, Packages: []string{"go"}}
}

func writeRootFS(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(f)
	tw := tar.NewWriter(zw)
	for name, body := range files {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = io.WriteString(tw, body)
	}
	tw.Close()
	zw.Close()
	f.Close()
}

func readRootFS(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(tr)
		out[h.Name] = string(b)
	}
	return out
}

// The lockdown is in the image before the first start: UNCLI's wsl.conf
// replaces any the image had, and everything else is kept.
func TestWithWSLConf(t *testing.T) {
	sp := spec(t)
	dst := filepath.Join(t.TempDir(), "locked.tar.gz")
	if err := withWSLConf(sp.RootFS, dst); err != nil {
		t.Fatal(err)
	}
	got := readRootFS(t, dst)
	if got["./etc/hostname"] != "localhost\n" || got["./etc/wsl.conf"] != wslConf || len(got) != 2 {
		t.Errorf("image = %v", got)
	}
}

func TestBuild(t *testing.T) {
	f := &fake{answer: func(a []string) (string, error) {
		if slices.Contains(a, "-s") && a[3] != "root" {
			return "uncli\ndisabled\n1\n0\n", nil // the lockdown check
		}
		return "", nil
	}}
	var steps []string
	if err := build(context.Background(), spec(t), func(s string) { steps = append(steps, s) }, f.run, func() string { return "Ubuntu" }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(steps, []string{"import", "packages", "lockdown"}) {
		t.Errorf("steps = %v", steps)
	}
	// Locked down from the first start: no stop and start again, which
	// would disturb other tools sharing WSL for nothing.
	if f.has("--terminate") {
		t.Error("a good build terminated its distro")
	}
	if !f.has("--import", "uncli-dev") || !f.has("--set-default", "Ubuntu") {
		t.Errorf("calls = %q", f.calls)
	}
	if f.has("--unregister") {
		t.Error("a good build was removed")
	}
	for _, c := range f.calls {
		if slices.Contains(c, "--") {
			t.Errorf("%q uses a plain --", c)
		}
	}
}

func TestFailedBuildIsRemoved(t *testing.T) {
	f := &fake{answer: func(a []string) (string, error) {
		if slices.Contains(a, "-s") {
			return "", errors.New("apk: network down")
		}
		return "", nil
	}}
	err := build(context.Background(), spec(t), nil, f.run, func() string { return "" })
	if err == nil || !strings.Contains(err.Error(), "network down") {
		t.Fatalf("err = %v", err)
	}
	if !f.has("--terminate", "uncli-dev") || !f.has("--unregister", "uncli-dev") {
		t.Error("the half-built distro was left behind, or removed without stopping it first")
	}
	if f.has("--set-default") {
		t.Error("there was no default to put back")
	}
}

func TestBuildRefusesOtherNames(t *testing.T) {
	s := spec(t)
	for _, n := range []string{"Ubuntu", "uncli-", "uncli-A B"} {
		s.Name = n
		f := &fake{}
		if build(context.Background(), s, nil, f.run, func() string { return "" }) == nil || len(f.calls) != 0 {
			t.Errorf("%q was accepted", n)
		}
	}
}

// A wedged WSL doesn't hang UNCLI: wsl.exe that never answers is reported
// as unresponsive once the time is up.
func TestStatusWhenWSLHangs(t *testing.T) {
	askTimeout = 50 * time.Millisecond
	t.Cleanup(func() { askTimeout = 15 * time.Second })
	hang := func(ctx context.Context, _ io.Reader, _ ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	start := time.Now()
	s, err := checkStatus(context.Background(), hang)
	if err != nil || !s.Unresponsive || s.Installed {
		t.Errorf("status = %+v, %v", s, err)
	}
	if time.Since(start) > time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

// A runtime's own environment crosses into WSL with the command's.
func TestRuntimeEnv(t *testing.T) {
	r := &Runtime{Distro: "uncli-dev", Env: map[string]string{"MCP_CONNECTION_NONBLOCKING": "0"}}
	cmd := r.command(core.Command{Env: map[string]string{"FOO": "1"}}, "/w")
	if cmd.Env["MCP_CONNECTION_NONBLOCKING"] != "0" || cmd.Env["WSLENV"] != "FOO:MCP_CONNECTION_NONBLOCKING:NODE_EXTRA_CA_CERTS" {
		t.Errorf("env = %v", cmd.Env)
	}
}

func TestHas(t *testing.T) {
	f := &fake{answer: func(a []string) (string, error) {
		if a[len(a)-1] == "bash" {
			return "", errors.New("exit status 1")
		}
		return "", nil
	}}
	r := &Runtime{Distro: "uncli-dev", run: f.run}
	if r.Has(context.Background(), "bash") || !r.Has(context.Background(), "git") {
		t.Error("wrong answer")
	}
	if !slices.Contains(f.calls[0], "--exec") || slices.Contains(f.calls[0], "--") {
		t.Errorf("call = %q", f.calls[0])
	}
}

// Setup steps run as root after the packages, in order; a failing one
// fails the build and says which.
func TestBuildSetupSteps(t *testing.T) {
	sp := spec(t)
	sp.Setup = []string{"npm i -g pnpm", "echo two"}
	// A distro whose relock prints sum and whose user is who.
	distro := func(sum, who string) *fake {
		f := &fake{}
		f.answer = func(a []string) (string, error) {
			switch f.stdins[len(f.stdins)-1] {
			case relock:
				return sum + "  /etc/wsl.conf\n", nil
			case becomesRoot:
				return who + "\n", nil
			case checkLockdown:
				return "uncli\ndisabled\n1\n0\n", nil
			}
			return "", nil
		}
		return f
	}
	f := distro(wslConfSum(), "user")
	var steps []string
	if err := build(context.Background(), sp, func(s string) { steps = append(steps, s) }, f.run, func() string { return "" }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(steps, []string{"import", "packages", "setup", "lockdown"}) {
		t.Errorf("steps = %v", steps)
	}
	if !strings.Contains(f.stdins[2], "npm i -g pnpm") || !strings.Contains(f.stdins[3], "echo two") || f.calls[2][3] != "root" {
		t.Errorf("setup calls = %q / %q", f.calls[2], f.stdins[2:4])
	}
	// wsl.conf is written again after the steps, and who's asked as the CLI's user.
	if f.stdins[4] != relock || !strings.Contains(relock, wslConf) || f.stdins[5] != becomesRoot || f.calls[5][3] != User {
		t.Errorf("after the steps: %q / %q", f.calls[4:6], f.stdins[4:6])
	}

	// A step that loosens the lockdown fails the build.
	if err := build(context.Background(), sp, nil, distro("0000", "user").run, func() string { return "" }); err == nil || !strings.Contains(err.Error(), "lockdown settings couldn't be restored") {
		t.Errorf("tampered wsl.conf: err = %v", err)
	}
	if err := build(context.Background(), sp, nil, distro(wslConfSum(), "root").run, func() string { return "" }); err == nil || !strings.Contains(err.Error(), "become root") {
		t.Errorf("sudo: err = %v", err)
	}

	calls := 0
	bad := &fake{answer: func(a []string) (string, error) {
		if slices.Contains(a, "-s") && a[3] == "root" {
			calls++
			if calls == 3 { // packages, step 1, then step 2 fails
				return "", errors.New("exit status 127")
			}
		}
		return "", nil
	}}
	err := build(context.Background(), sp, nil, bad.run, func() string { return "" })
	if err == nil || !strings.Contains(err.Error(), "setup step 2 (echo two) failed") {
		t.Errorf("err = %v", err)
	}
}

// A locked file goes in as root, owned by root, read-only and immutable
// (unlocking and replacing any copy already there); nil removes it.
func TestWriteLockedFile(t *testing.T) {
	var calls [][]string
	var input []string
	r := &Runtime{Distro: "uncli-sandbox", run: func(_ context.Context, stdin io.Reader, args ...string) ([]byte, error) {
		calls = append(calls, args)
		b := []byte{}
		if stdin != nil {
			b, _ = io.ReadAll(stdin)
		}
		input = append(input, string(b))
		return nil, nil
	}}
	if err := r.WriteLockedFile(context.Background(), "/home/uncli/.claude/CLAUDE.md", []byte("Be brief.\n")); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteLockedFile(context.Background(), "/home/uncli/.claude/CLAUDE.md", nil); err != nil {
		t.Fatal(err)
	}
	write, remove := strings.Join(calls[0], " "), strings.Join(calls[1], " ")
	for _, want := range []string{"--user root", `chattr -i "$f"`, `chown root:root "$f"`, `chmod 0444 "$f"`, `chattr +i "$f"`, "/home/uncli/.claude/CLAUDE.md write " + User} {
		if !strings.Contains(write, want) {
			t.Errorf("writing lacks %q: %s", want, write)
		}
	}
	if input[0] != "Be brief.\n" {
		t.Errorf("wrote %q", input[0])
	}
	if !strings.Contains(remove, "/home/uncli/.claude/CLAUDE.md remove") || input[1] != "" {
		t.Errorf("removing: %s, %q", remove, input[1])
	}
}

// A package the system doesn't have is named, in both package managers' words.
func TestBuildNamesAMissingPackage(t *testing.T) {
	for _, said := range []string{
		"exit status 100: E: Unable to locate package py3-pip\nE: Unable to locate package go-tools",
		"exit status 2: ERROR: unable to select packages:\n  py3-pip (no such package):\n    required by: world[py3-pip]\n  go-tools (no such package):",
	} {
		f := &fake{answer: func(a []string) (string, error) {
			if slices.Contains(a, "-s") {
				return "", errors.New(said)
			}
			return "", nil
		}}
		err := build(context.Background(), spec(t), nil, f.run, func() string { return "" })
		if err == nil || !strings.Contains(err.Error(), "has no package called py3-pip or go-tools") {
			t.Errorf("err = %v", err)
		}
	}
}
