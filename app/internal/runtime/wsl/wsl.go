// Package wsl runs CLI processes in WSL distros that UNCLI creates and owns
// (decision 0011): one per container profile, named uncli-<profile>,
// locked down so it sees only the folders UNCLI mounts and can't start
// Windows programs. The CLI talks over stdin and stdout exactly as it does
// locally, through wsl.exe.
package wsl

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/runtime/local"
)

// Exe is wsl.exe.
const Exe = "wsl.exe"

// TokenEnv carries the CLI's OAuth token into the distro.
const TokenEnv = "CLAUDE_CODE_OAUTH_TOKEN"

// ErrNoToken means no one has signed in for containers yet.
var ErrNoToken = errors.New("sign in for containers first")

// DistroName is the distro of a container profile.
func DistroName(profile string) string { return "uncli-" + profile }

var profileRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)

// ValidProfile reports whether an id can name a distro.
func ValidProfile(id string) bool { return profileRE.MatchString(id) }

// Runtime starts the CLI in one distro. It implements core.Runtime.
type Runtime struct {
	Distro string
	// Token returns the CLI's OAuth token, kept in the OS credential store.
	Token func() (string, error)
	// Prepare runs before each CLI start, once the session folder (host)
	// is mounted at cli: what the container shares of the user's setup
	// (memories, MCP servers, folders). It returns environment for that CLI
	// alone (where a share is, say). Optional.
	Prepare func(ctx context.Context, r *Runtime, host, cli string) (map[string]string, error)
	// Env is added to every CLI the runtime starts (through WSLENV).
	Env map[string]string
	// Briefing is what a session is told about the container (what's
	// mounted, where the secrets are), once it has been prepared. Optional.
	Briefing func() string
	// Account reports whether the CLI signs in with an account of its own
	// in the container (mounted by Prepare) instead of the token, which
	// would take priority over it. Optional.
	Account func() bool
	// Local is the paths in a session's folder the container keeps on its
	// own disk (relative, with forward slashes, already checked), bound over
	// the folder wherever it's mounted. Optional.
	Local func() []string
	// Ensure runs before each CLI start, before anything is asked of the
	// distro: a session's own copy of a container is made here when it
	// isn't there. Optional.
	Ensure func(ctx context.Context) error
	// InternetOnly reports whether the container is kept to the internet,
	// with this PC and the local network refused (netlimit.go), from its
	// next CLI start. Optional.
	InternetOnly func() bool

	run runner

	mu     sync.Mutex
	keeper core.Proc
	live   map[*gentle]bool // the CLIs it started that are still running
	mounts map[string]Mount // what UNCLI mounted while the keeper holds the distro up, by target
}

// New is the runtime for a container profile's distro.
func New(profile string, token func() (string, error)) *Runtime {
	return &Runtime{Distro: DistroName(profile), Token: token, run: execRunner}
}

func (r *Runtime) ID() string { return "wsl" }

// Start runs the CLI's Linux build in the distro, in the session folder
// mounted at its place under /workspace. cmd.Path (the Windows binary) is
// replaced by the distro's own CLI; the command's environment and the
// token cross into WSL through WSLENV, and nothing else from Windows does.
func (r *Runtime) Start(ctx context.Context, cmd core.Command, workdir string) (core.Proc, error) {
	return r.StartWith(ctx, cmd, workdir, nil, nil)
}

// StartWith is Start with more Windows folders for the CLI to see beside
// the session folder (a session's own, by path; true for those it may
// write to), each mounted at its own place under /workspace. files are
// files in the session folder or those folders (by Windows path) that the
// distro shows with this content instead (showFiles).
func (r *Runtime) StartWith(ctx context.Context, cmd core.Command, workdir string, more map[string]bool, files map[string]string) (core.Proc, error) {
	token := ""
	if r.Account == nil || !r.Account() {
		t, err := r.Token()
		if err != nil {
			return nil, err
		}
		if t == "" {
			return nil, ErrNoToken
		}
		token = t
	}
	if r.Ensure != nil {
		if err := r.Ensure(ctx); err != nil {
			return nil, err
		}
	}
	if err := r.hostNet(ctx); err != nil {
		return nil, err
	}
	var err error
	dir := "/home/" + User
	extra := map[string]string{MountsEnv: ManifestPath}
	if workdir != "" {
		if dir, err = r.Mount(ctx, workdir); err != nil {
			return nil, err
		}
		if err := r.mountMore(ctx, more); err != nil {
			return nil, err
		}
		if err := r.showFiles(ctx, append(slices.Sorted(maps.Keys(more)), workdir), files); err != nil {
			return nil, err
		}
		if r.Prepare != nil {
			env, err := r.Prepare(ctx, r, workdir, dir)
			if err != nil {
				return nil, err
			}
			for k, v := range env {
				extra[k] = v
			}
		}
	}
	if len(cmd.Env) > 0 {
		for k, v := range cmd.Env {
			extra[k] = v
		}
	}
	cmd.Env = extra
	p, err := local.New().Start(ctx, r.command(cmd, dir, token), "")
	if err != nil {
		return nil, err
	}
	g := gently(p, stopGrace)
	r.mu.Lock()
	if r.live == nil {
		r.live = map[*gentle]bool{}
	}
	r.live[g] = true
	r.mu.Unlock()
	go func() {
		<-g.done
		r.mu.Lock()
		delete(r.live, g)
		r.mu.Unlock()
	}()
	return g, nil
}

// command is the wsl.exe command that runs cmd in dir. --exec passes each
// argument as it is: after a plain --, wsl.exe hands the line to a Linux
// shell, which would expand $ and run anything after a ;.
func (r *Runtime) command(cmd core.Command, dir, token string) core.Command {
	args := append([]string{"--distribution", r.Distro, "--user", User, "--cd", dir, "--exec", CLIPath}, cmd.Args...)
	// Node trusts what the distro trusts, Windows' own authorities included
	// (hostNet); a command or profile may say otherwise.
	env := map[string]string{CAEnv: CABundle}
	names := []string{CAEnv}
	for k, v := range r.Env {
		env[k] = v
		names = append(names, k)
	}
	for k, v := range cmd.Env {
		env[k] = v
		names = append(names, k)
	}
	if token != "" {
		env[TokenEnv] = token
		names = append(names, TokenEnv)
	}
	sort.Strings(names)
	env["WSLENV"] = strings.Join(dedupe(names), ":")
	env["WSL_UTF8"] = "1"
	return core.Command{Path: Exe, Args: args, Env: env, EnvDrop: cmd.EnvDrop}
}

func dedupe(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// MountPoint is where a Windows folder appears in the distro: under
// /workspace, by its name and a hash of its full path, so two folders with
// the same name don't meet.
func MountPoint(host string) string {
	clean := strings.ToLower(filepath.Clean(host))
	sum := sha256.Sum256([]byte(clean))
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, strings.ToLower(filepath.Base(filepath.Clean(host))))
	name = strings.Trim(name, "-.")
	if name == "" {
		name = "folder"
	}
	if len(name) > 40 {
		name = name[:40]
	}
	return WorkspaceRoot + "/" + name + "-" + hex.EncodeToString(sum[:4])
}

// HostPath maps a path the CLI sees back to Windows, for a session whose
// folder is host; ok is false for paths outside it.
func HostPath(host, p string) (string, bool) {
	point := MountPoint(host)
	switch {
	case p == point:
		return filepath.Clean(host), true
	case strings.HasPrefix(p, point+"/"):
		return filepath.Join(filepath.Clean(host), filepath.FromSlash(strings.TrimPrefix(p, point+"/"))), true
	}
	return "", false
}

// HostPath maps a path the CLI reported for a session in host back to it.
func (r *Runtime) HostPath(host, p string) (string, bool) { return HostPath(host, p) }

// Mount makes a Windows folder visible in the distro and returns where,
// with the container's own copies of its local paths over it (Local).
// Mounts last while the distro runs, so the runtime keeps it running.
func (r *Runtime) Mount(ctx context.Context, host string) (string, error) {
	if !filepath.IsAbs(host) {
		return "", fmt.Errorf("%q is not a full path", host)
	}
	if st, err := os.Stat(host); err != nil || !st.IsDir() {
		return "", fmt.Errorf("the folder %s doesn't exist", host)
	}
	point := MountPoint(host)
	if err := r.MountFolder(ctx, Mount{Name: "project", Source: host, Target: point, Access: ReadWrite, Kind: KindBuiltin}); err != nil {
		return "", err
	}
	return point, r.mountLocal(ctx, point)
}

// MountAt mounts a Windows folder read-write at a path in the distro, as
// one of UNCLI's own (kept running so it stays).
func (r *Runtime) MountAt(ctx context.Context, host, at string) error {
	return r.MountFolder(ctx, Mount{Name: path.Base(at), Source: host, Target: at, Access: ReadWrite, Kind: KindBuiltin})
}

// Unmount unmounts a path in the distro if something is mounted there,
// with whatever is mounted under it (first: a project's local paths go
// before the project).
func (r *Runtime) Unmount(ctx context.Context, at string) error {
	_, err := r.run(ctx, nil, "--distribution", r.Distro, "--user", "root", "--exec", "sh", "-c", unmountScript, "sh", at)
	if err == nil {
		r.mu.Lock()
		r.forget(at)
		r.mu.Unlock()
	}
	return err
}

// Mounted reports whether something is mounted at a path in the distro.
func (r *Runtime) Mounted(ctx context.Context, at string) bool {
	_, err := r.run(ctx, nil, "--distribution", r.Distro, "--user", "root", "--exec", "mountpoint", "-q", at)
	return err == nil
}

// Has reports whether a program is installed in the distro.
func (r *Runtime) Has(ctx context.Context, program string) bool {
	_, err := r.run(ctx, nil, "--distribution", r.Distro, "--user", User, "--exec", "sh", "-c", `command -v "$1" >/dev/null`, "sh", program)
	return err == nil
}

// WriteFile writes a file as the CLI's user, creating its folder.
func (r *Runtime) WriteFile(ctx context.Context, at string, data []byte) error {
	_, err := r.run(ctx, bytes.NewReader(data), "--distribution", r.Distro, "--user", User, "--exec", "sh", "-c", `mkdir -p "$(dirname "$1")" && cat > "$1"`, "sh", at)
	return err
}

// WriteLockedFile puts a file in place that the CLI's user can read but
// not change: owned by root, read-only, and immutable where the file
// system allows (chattr +i), so a save fails out loud however it's done,
// even by writing a new file and renaming it over this one, which a
// read-only file alone would let through. A copy already there is
// unlocked and replaced. nil data removes the copy instead.
func (r *Runtime) WriteLockedFile(ctx context.Context, at string, data []byte) error {
	script := `f=$1; d=$(dirname "$f"); [ -e "$f" ] && { chattr -i "$f" 2>/dev/null; rm -f "$f"; }
[ "$2" = remove ] && exit 0
[ -d "$d" ] || { mkdir -p "$d" && chown "$3:$3" "$d"; } || exit 1
cat > "$f" && chown root:root "$f" && chmod 0444 "$f" && { chattr +i "$f" 2>/dev/null || true; }`
	mode, in := "write", bytes.NewReader(data)
	if data == nil {
		mode, in = "remove", bytes.NewReader(nil)
	}
	_, err := r.run(ctx, in, "--distribution", r.Distro, "--user", "root", "--exec", "sh", "-c", script, "sh", at, mode, User)
	return err
}

// ReadFile reads a file as the CLI's user; a missing one is empty.
func (r *Runtime) ReadFile(ctx context.Context, at string) ([]byte, error) {
	return r.run(ctx, nil, "--distribution", r.Distro, "--user", User, "--exec", "sh", "-c", `[ -f "$1" ] && cat "$1" || true`, "sh", at)
}

// keepRunning starts a process that holds the distro up, so its mounts
// stay; WSL stops a distro soon after its last process exits.
func (r *Runtime) keepRunning(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keeper != nil {
		return nil
	}
	// A new keeper means the distro may have stopped: what was mounted may
	// be gone, so nothing is taken for granted.
	r.mounts = map[string]Mount{}
	// It waits on its input: closing that ends it, with nothing killed.
	// First it closes the GUI bridge, for a distro built before its boot
	// command did (closeGUI).
	lp, err := local.New().Start(context.Background(), core.Command{Path: Exe,
		Args: []string{"--distribution", r.Distro, "--user", "root", "--exec", "sh", "-c", closeGUI + "; read _ || true"},
		Env:  map[string]string{"WSL_UTF8": "1"}}, "")
	if err != nil {
		return fmt.Errorf("could not start %s: %w", r.Distro, err)
	}
	p := gently(lp, stopGrace)
	go func() { _, _ = io.Copy(io.Discard, p.Stdout()) }()
	go func() { _, _ = io.Copy(io.Discard, p.Stderr()) }()
	go func() {
		_ = p.Wait()
		r.mu.Lock()
		if r.keeper == p {
			r.keeper = nil
		}
		r.mu.Unlock()
	}()
	r.keeper = p
	return nil
}

// Close lets the distro stop.
func (r *Runtime) Close() {
	r.mu.Lock()
	p := r.keeper
	r.keeper = nil
	live := make([]*gentle, 0, len(r.live))
	for g := range r.live {
		live = append(live, g)
	}
	r.mu.Unlock()
	// The CLIs first, asked to end and given the grace period, so nothing
	// is still running in the distro when the process holding it goes.
	for _, g := range live {
		_ = g.Kill()
	}
	deadline := time.Now().Add(stopGrace + time.Second)
	for _, g := range live {
		g.wait(time.Until(deadline))
	}
	if p != nil {
		// The local paths go before the projects they're over do, with the
		// distro.
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		r.unmountLocal(ctx)
		cancel()
		_ = p.Kill()
		if g, ok := p.(*gentle); ok {
			g.wait(stopGrace + time.Second)
		}
	}
}

// stopGrace is how long a process UNCLI started in a distro gets to end by
// itself once its input is closed, before it's killed. WSL is shared with
// other tools (Docker, Podman, dev containers), so UNCLI stops what it
// started gently and by PID, never by name or with wsl --shutdown.
var stopGrace = 5 * time.Second

// gentle is a wsl.exe process UNCLI started. Kill closes its input (the
// CLI and the keeper end on that) and kills it, by its own PID, only if
// it's still running after the grace period; it doesn't block.
type gentle struct {
	core.Proc
	grace time.Duration
	done  chan struct{}
	once  sync.Once
	stop  sync.Once
}

func gently(p core.Proc, grace time.Duration) *gentle {
	return &gentle{Proc: p, grace: grace, done: make(chan struct{})}
}

func (g *gentle) Wait() error {
	err := g.Proc.Wait()
	g.once.Do(func() { close(g.done) })
	return err
}

func (g *gentle) Kill() error {
	g.stop.Do(func() {
		if c, ok := g.Proc.Stdin().(io.Closer); ok {
			_ = c.Close()
		}
		go func() {
			select {
			case <-g.done:
			case <-time.After(g.grace):
				_ = g.Proc.Kill()
			}
		}()
	})
	return nil
}

// wait waits up to d for the process to end.
func (g *gentle) wait(d time.Duration) {
	select {
	case <-g.done:
	case <-time.After(d):
	}
}

// runner runs wsl.exe to completion with optional stdin.
type runner func(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error)

// execRunner runs the real wsl.exe. WSL_UTF8 makes its own messages UTF-8
// (they're UTF-16 otherwise).
func execRunner(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	c := exec.CommandContext(ctx, Exe, args...)
	c.Env = append(os.Environ(), "WSL_UTF8=1")
	hide(c)
	c.Stdin = stdin
	var stderr strings.Builder
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(string(out))
		}
		return out, wslError(err, msg)
	}
	return out, nil
}

// wslError is wsl.exe's failure with what it said: ErrNotBuilt for a distro
// WSL doesn't have, else its message without the footer.
func wslError(err error, msg string) error {
	if strings.Contains(msg, "WSL_E_DISTRO_NOT_FOUND") {
		return notBuilt{err}
	}
	if msg = wslMessage(msg); msg != "" {
		return fmt.Errorf("%w: %s", err, msg)
	}
	return err
}

// ErrNotBuilt: WSL has no distro for the container. It was never built, a
// rebuild stopped between removing the old one and importing the new one,
// or WSL lost it. Its conversations are kept apart (wsl-data), so building
// it again brings them back.
var ErrNotBuilt = errors.New("this container isn't built: WSL has no distro for it. Build it in Settings → Containers (its conversations are kept)")

// notBuilt is ErrNotBuilt, keeping wsl.exe's exit error too.
type notBuilt struct{ exit error }

func (e notBuilt) Error() string   { return ErrNotBuilt.Error() }
func (e notBuilt) Unwrap() []error { return []error{ErrNotBuilt, e.exit} }

// wslMessage is what wsl.exe said went wrong, on one line, without the
// footer WSL 3 adds to every error ("If this error was unexpected, please
// consider searching for existing issues…"), which comes last and used to be
// all that showed.
func wslMessage(s string) string {
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "If this error was unexpected") {
			continue
		}
		keep = append(keep, l)
	}
	return strings.Join(keep, " ")
}
