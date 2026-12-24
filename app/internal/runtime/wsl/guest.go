package wsl

import (
	"context"
	"path"
	"path/filepath"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// Home is the CLI's user's home folder in every distro.
const Home = "/home/" + User

// CLIRoot is where the distro shows the CLIs' Linux builds: UNCLI's own
// downloaded copies on Windows, mounted read-only. They take no room in the
// container, nothing in it can change them, and a new version needs no
// rebuild (decision 0052).
const CLIRoot = "/opt/uncli"

// CLI is one provider's CLI as a session in a container runs it.
type CLI struct {
	Provider string // its id
	Dir      string // the Windows folder with its Linux build, named for its version
	Program  string // the program in it, with forward slashes
	// SignIn returns the environment that signs the CLI in, or why it
	// can't start signed out (ErrNoToken). Optional.
	SignIn func() (map[string]string, error)
	// Prepare runs before each CLI start, once the session folder (host)
	// is mounted at cli: what the container shares of the user's setup
	// (memories, MCP servers, folders). It returns environment for that CLI
	// alone (where a share is, say). Optional.
	Prepare func(ctx context.Context, r *Runtime, host, cli string) (map[string]string, error)
	// Ended runs once a CLI it started is gone. Optional.
	Ended func()
}

func (c CLI) folder() string { return path.Join(CLIRoot, c.Provider, filepath.Base(c.Dir)) }

// Path is the program as the distro has it.
func (c CLI) Path() string { return path.Join(c.folder(), c.Program) }

// Guest runs one provider's CLI in a distro. It implements core.Runtime.
type Guest struct {
	*Runtime
	CLI CLI
}

// Guest is the runtime of a provider's CLI in this distro.
func (r *Runtime) Guest(c CLI) *Guest { return &Guest{Runtime: r, CLI: c} }

func (g *Guest) Start(ctx context.Context, cmd core.Command, workdir string) (core.Proc, error) {
	return g.startWith(ctx, g.CLI, cmd, workdir, nil, nil)
}

// StartWith is Start with more Windows folders beside the session folder,
// and files shown with other content (startWith).
func (g *Guest) StartWith(ctx context.Context, cmd core.Command, workdir string, more map[string]bool, files map[string]string) (core.Proc, error) {
	return g.startWith(ctx, g.CLI, cmd, workdir, more, files)
}

// Command is a one-off command of the CLI's (a sign-in), run as its user in
// its home folder, with its program mounted.
func (g *Guest) Command(ctx context.Context, cmd core.Command) (core.Command, error) {
	g.starting.Lock()
	defer g.starting.Unlock()
	if g.Ensure != nil {
		if err := g.Ensure(ctx); err != nil {
			return core.Command{}, err
		}
	}
	if err := g.hostNet(ctx); err != nil {
		return core.Command{}, err
	}
	if err := g.mountCLI(ctx, g.CLI); err != nil {
		return core.Command{}, err
	}
	return g.command(cmd, Home), nil
}

func (r *Runtime) mountCLI(ctx context.Context, c CLI) error {
	return r.MountFolder(ctx, Mount{Name: c.Provider + " (the CLI)", Source: c.Dir, Target: c.folder(), Access: ReadOnly, Kind: KindBuiltin})
}
