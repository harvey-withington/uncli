package manifest

import (
	"fmt"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// A plugin's CLI in a container (decision 0052): its Linux build, and a
// state folder that's on this computer but that the CLI sees at a path of
// the container's. What UNCLI writes goes to the first, and what the CLI is
// told (arguments, environment, links to files) names the second.

// guestPlatforms are the containers' systems as install.builds names them.
var guestPlatforms = map[string]string{core.GuestUbuntu: "linux", core.GuestAlpine: "linux-musl"}

// guestSystems are the systems the pinned version has a build for.
func (m *Manifest) guestSystems() []string {
	var out []string
	for _, s := range []string{core.GuestUbuntu, core.GuestAlpine} {
		if _, ok := m.Install.Builds[m.Install.Pinned][guestPlatforms[s]+"/"+runtime.GOARCH]; ok {
			out = append(out, s)
		}
	}
	return out
}

// GuestInstaller fetches the CLI's Linux build, kept beside the folder of
// the one this computer runs.
func (a *Adapter) GuestInstaller(system string) (core.Installer, error) {
	goos := guestPlatforms[system]
	if a.M.Container == nil {
		return nil, fmt.Errorf("the %s plugin doesn't say it can run in a container", a.M.Name)
	}
	if _, ok := a.M.Install.Builds[a.M.Install.Pinned][goos+"/"+runtime.GOARCH]; !ok {
		return nil, fmt.Errorf("%s has no build for %s", a.M.Name, system)
	}
	i := NewInstaller(a.M, a.installer.Dir+"-"+goos)
	i.GOOS, i.GOARCH, i.Client = goos, runtime.GOARCH, a.installer.Client
	return i, nil
}

func (a *Adapter) GuestSignIn() core.GuestSignIn {
	si := core.GuestSignIn{OwnState: true}
	if c := a.M.Container; c != nil {
		si.Optional = c.Optional
		for _, f := range c.SignIn {
			si.Files = append(si.Files, strings.TrimPrefix(f, "{state}/"))
		}
	}
	return si
}

// InGuest is the adapter for one CLI in a container.
func (a *Adapter) InGuest(p core.GuestPlace) core.Adapter { return a.At(p) }

// At is InGuest, for an adapter built on this one.
func (a *Adapter) At(p core.GuestPlace) *Adapter {
	g := *a
	g.StateDir, g.guest = p.State, &p
	return &g
}

// statePath is the state folder as the CLI sees it.
func (a *Adapter) statePath() string {
	if a.guest != nil {
		return a.guest.GuestState
	}
	return a.StateDir
}

// seen is a file in the state folder, by the path the CLI sees it at.
func (a *Adapter) seen(file string) string {
	if a.guest == nil {
		return file
	}
	rel, err := filepath.Rel(a.StateDir, file)
	if err != nil {
		return file
	}
	return path.Join(a.guest.GuestState, filepath.ToSlash(rel))
}

// goos is the system the CLI runs on.
func (a *Adapter) goos() string {
	if a.guest != nil {
		return "linux"
	}
	return runtime.GOOS
}
