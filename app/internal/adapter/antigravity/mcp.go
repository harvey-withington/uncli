package antigravity

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/adapter/mcpconfig"
	"github.com/harvey-withington/uncli/app/internal/adapter/statefile"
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
	hooksFile     = "hooks.json" // limits.go
	cliData       = "antigravity-cli"
)

// stateFor is the state folder a session's CLI runs with: the shared one,
// or the session's own when its MCP servers differ from the shared ones
// (servers it is given, an isolated session leaving the user's out, the
// user's that a host's replace, LaunchSpec.HideMCP, or a token UNCLI
// signed in with, LaunchSpec.MCPTokens), or its limits need a hook
// (limits.go).
func (a *Adapter) stateFor(s core.LaunchSpec) (string, error) {
	servers, own, err := a.serversFor(s)
	if err != nil {
		return "", err
	}
	if a.guest != nil {
		return a.StateDir, a.guestState(servers)
	}
	if !own && len(deniedTools(s.Limits)) == 0 {
		return a.StateDir, nil
	}
	if s.Session == "" {
		return "", errors.New("the Antigravity CLI can only be given MCP servers or limits for a session")
	}
	dir := filepath.Join(a.StateDir, "sessions", safeName(s.Session))
	if err := a.linkShared(dir); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
	if err != nil {
		return "", err
	}
	// It may hold a host's token, or one UNCLI signed in with.
	if err := statefile.Write(filepath.Join(dir, "config", mcpConfigFile), b, 0o600); err != nil {
		return "", err
	}
	return dir, nil
}

// serversFor is the MCP servers a session's CLI gets, in the CLI's own
// form, and whether they aren't simply the shared config's.
func (a *Adapter) serversFor(s core.LaunchSpec) (map[string]json.RawMessage, bool, error) {
	extra, err := mcpconfig.Load(s.MCPConfig, s.Workdir)
	if err != nil {
		return nil, false, err
	}
	user := a.userServers()
	keepUser := !s.Isolated || s.ShareMCP
	if a.guest != nil {
		if user, extra, err = a.guestServers(s); err != nil {
			return nil, false, err
		}
		keepUser = true
	}
	own := len(extra) > 0 || (!keepUser && len(user) > 0)
	servers := map[string]json.RawMessage{}
	if keepUser {
		for name, raw := range user {
			// Those a host's server replaces aren't given (decision 0047).
			if slices.Contains(s.HideMCP, name) {
				own = true
				continue
			}
			servers[name] = raw
		}
	}
	for name, srv := range extra {
		b, err := json.Marshal(agyServer(srv))
		if err != nil {
			return nil, false, err
		}
		servers[name] = b
	}
	// A server UNCLI signed in to gets its token as a header, unless it
	// brings one of its own (decision 0048).
	for name, raw := range servers {
		if with, ok := withToken(raw, s.MCPTokens); ok {
			servers[name], own = with, true
		}
	}
	return servers, own, nil
}

// withToken is a server's config with UNCLI's token for its address in
// an Authorization header, if UNCLI has one and the server has no
// Authorization header of its own.
func withToken(raw json.RawMessage, tokens map[string]string) (json.RawMessage, bool) {
	if len(tokens) == 0 {
		return nil, false
	}
	var srv map[string]any
	if json.Unmarshal(raw, &srv) != nil {
		return nil, false
	}
	addr, _ := srv["serverUrl"].(string)
	if addr == "" {
		addr, _ = srv["url"].(string)
	}
	token := tokens[addr]
	if token == "" {
		return nil, false
	}
	headers, _ := srv["headers"].(map[string]any)
	for k := range headers {
		if strings.EqualFold(k, "Authorization") {
			return nil, false
		}
	}
	if headers == nil {
		headers = map[string]any{}
	}
	headers["Authorization"] = "Bearer " + token
	srv["headers"] = headers
	b, err := json.Marshal(srv)
	if err != nil {
		return nil, false
	}
	return b, true
}

// MCPServersOf is the MCP servers a session's CLI is given, for UNCLI to
// show and sign in to (core.MCPLister): each with whether its config
// turns it off and how many tools the CLI last found on it (the files it
// keeps for them in its state folder).
func (a *Adapter) MCPServersOf(s core.LaunchSpec) []core.ListedMCPServer {
	s.MCPTokens = nil
	servers, _, err := a.serversFor(s)
	if err != nil {
		return nil
	}
	var out []core.ListedMCPServer
	for _, u := range mcpconfig.Users(servers) {
		var flags struct {
			Disabled bool `json:"disabled"`
		}
		_ = json.Unmarshal(servers[u.Name], &flags)
		out = append(out, core.ListedMCPServer{UserMCPServer: u, Disabled: flags.Disabled, Tools: a.toolsOf(u.Name)})
	}
	return out
}

// toolsOf is how many tools the CLI last found on a server: it keeps a
// file for each in antigravity-cli/mcp/<server>.
func (a *Adapter) toolsOf(server string) int {
	entries, err := os.ReadDir(filepath.Join(a.StateDir, cliData, "mcp", server))
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			n++
		}
	}
	return n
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
			err = statefile.Write(to, b, 0o644)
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
