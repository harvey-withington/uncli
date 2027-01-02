package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"

	plugin "github.com/harvey-withington/uncli/app/internal/adapter/manifest"
	"github.com/harvey-withington/uncli/app/internal/adapter/mcpconfig"
	"github.com/harvey-withington/uncli/app/internal/adapter/statefile"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// The CLI in a container (decision 0052). Its Linux build and sign-in file
// are acp.yaml's, installed as a plugin's are; its state folder is the
// session's own, so its MCP servers are too, with no links to a shared one.

func (a *Adapter) guestACP() *plugin.Adapter {
	return plugin.New(acpManifest(), plugin.NewInstaller(acpManifest(), a.installer.Dir), a.StateDir, "")
}

func (a *Adapter) GuestInstaller(system string) (core.Installer, error) {
	return a.guestACP().GuestInstaller(system)
}

func (a *Adapter) GuestSignIn() core.GuestSignIn { return a.guestACP().GuestSignIn() }

func (a *Adapter) InGuest(p core.GuestPlace) core.Adapter {
	return &Adapter{installer: a.installer, StateDir: p.State, acp: a.acp.At(p), guest: &p, user: a.userServers()}
}

// guestServers are a container session's MCP servers: the user's own when
// the container shares them, and those it's given, all that can run there.
func (a *Adapter) guestServers(s core.LaunchSpec) (user map[string]json.RawMessage, extra map[string]mcpconfig.Server, err error) {
	user = map[string]json.RawMessage{}
	if a.guest.ShareMCP {
		for name, raw := range a.user {
			if b, ok := mcpconfig.ForLinux(raw); ok {
				user[name] = b
			}
		}
	}
	extra, err = mcpconfig.Load(s.MCPConfig, s.Workdir)
	extra, _ = mcpconfig.LinuxOnly(extra)
	return user, extra, err
}

// guestState writes the session's MCP servers into its state folder.
func (a *Adapter) guestState(servers map[string]json.RawMessage) error {
	if err := os.MkdirAll(filepath.Join(a.StateDir, "config"), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
	if err != nil {
		return err
	}
	return statefile.Write(filepath.Join(a.StateDir, "config", mcpConfigFile), b, 0o600)
}
