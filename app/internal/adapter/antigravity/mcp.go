package antigravity

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/adapter/mcpconfig"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// The CLI reads its MCP servers only from <state>/config/mcp_config.json
// (1.5.23): --settings refuses them, a workspace's mcp.json is read only
// for plugins, and it expands no variables in the file. That file is the
// whole state folder's, and the CLI picks up changes to it while it runs,
// so a session whose servers aren't the shared ones runs with a state
// folder of its own: sessions/<id>, its config its own, its conversations
// the shared ones (a link to the shared antigravity-cli folder), so it
// resumes as any session does.

const (
	mcpConfigFile = "mcp_config.json"
	hooksFile     = "hooks.json"
	cliData       = "antigravity-cli"
)

// stateFor is the state folder a session's CLI runs with: the shared one,
// or the session's own when its MCP servers differ from the shared ones
// (servers it is given, an isolated session leaving the user's out, or
// the user's that a host's replace, LaunchSpec.HideMCP).
func (a *Adapter) stateFor(s core.LaunchSpec) (string, error) {
	extra, err := mcpconfig.Load(s.MCPConfig, s.Workdir)
	if err != nil {
		return "", err
	}
	user := a.userServers()
	keepUser := !s.Isolated || s.ShareMCP
	// Those a host's server replaces aren't given (decision 0047).
	hidden := false
	if keepUser {
		for _, name := range s.HideMCP {
			if _, ok := user[name]; ok {
				if !hidden {
					user, hidden = maps.Clone(user), true
				}
				delete(user, name)
			}
		}
	}
	if len(extra) == 0 && !hidden && (keepUser || len(user) == 0) {
		return a.StateDir, nil
	}
	if s.Session == "" {
		return "", errors.New("the Antigravity CLI can only be given MCP servers for a session")
	}
	servers := map[string]any{}
	if keepUser {
		for name, raw := range user {
			servers[name] = raw
		}
	}
	for name, srv := range extra {
		servers[name] = agyServer(srv)
	}
	dir := filepath.Join(a.StateDir, "sessions", safeName(s.Session))
	if err := a.linkShared(dir); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
	if err != nil {
		return "", err
	}
	// It may hold a host's token.
	if err := writeIfChanged(filepath.Join(dir, "config", mcpConfigFile), b, 0o600); err != nil {
		return "", err
	}
	return dir, nil
}

// SharedMCP is the user's own servers a session is given (core.MCPSharer):
// those in the shared config, unless the session is isolated and doesn't
// share them.
func (a *Adapter) SharedMCP(s core.LaunchSpec) []core.UserMCPServer {
	if s.Isolated && !s.ShareMCP {
		return nil
	}
	return mcpconfig.Users(a.userServers())
}

// userServers are the servers in the shared state folder's config (the
// user's own, added with "agy mcp add"), as the CLI wrote them.
func (a *Adapter) userServers() map[string]json.RawMessage {
	b, err := os.ReadFile(filepath.Join(a.StateDir, "config", mcpConfigFile))
	if err != nil {
		return nil
	}
	var cfg struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(b, &cfg) != nil {
		return nil
	}
	return cfg.MCPServers
}

// agyServer is a server in the CLI's own form ("agy mcp add" writes it):
// a command, or a serverUrl with its headers.
func agyServer(s mcpconfig.Server) map[string]any {
	out := map[string]any{"disabled": false}
	if s.Transport() == "stdio" {
		out["command"] = s.Command
		if len(s.Args) > 0 {
			out["args"] = s.Args
		}
		if len(s.Env) > 0 {
			out["env"] = s.Env
		}
		return out
	}
	out["serverUrl"] = s.URL
	if len(s.Headers) > 0 {
		out["headers"] = s.Headers
	}
	return out
}

// linkShared makes dir a session's state folder: the shared conversations
// and the shared config's folders linked, its files copied, all but the
// MCP servers and hooks, which are the session's.
func (a *Adapter) linkShared(dir string) error {
	shared := filepath.Join(a.StateDir, "config")
	for _, d := range []string{filepath.Join(a.StateDir, cliData), shared, filepath.Join(dir, "config")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := link(filepath.Join(a.StateDir, cliData), filepath.Join(dir, cliData)); err != nil {
		return err
	}
	entries, err := os.ReadDir(shared)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if name == mcpConfigFile || name == hooksFile || strings.HasSuffix(name, ".tmp") {
			continue
		}
		from, to := filepath.Join(shared, name), filepath.Join(dir, "config", name)
		if e.IsDir() {
			err = link(from, to)
		} else if b, rerr := os.ReadFile(from); rerr == nil {
			err = writeIfChanged(to, b, 0o644)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// link makes to a link to the folder from, unless something is there.
func link(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return nil
	}
	if err := linkDir(from, to); err != nil {
		return fmt.Errorf("linking %s to %s: %w", to, from, err)
	}
	return nil
}

// safeName keeps a session id a single folder name.
func safeName(id string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, id)
}
