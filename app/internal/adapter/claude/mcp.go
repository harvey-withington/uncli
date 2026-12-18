package claude

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/harvey-withington/uncli/app/internal/adapter/mcpconfig"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// UserMCP is the MCP servers the user set up for the CLI everywhere (user
// scope, `claude mcp add -s user`), from its ~/.claude.json. An isolated
// session gets them with --mcp-config when its profile shares them, since
// it reads none of the user's settings.
func UserMCP(claudeJSON []byte) map[string]json.RawMessage {
	var cfg struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(claudeJSON, &cfg) != nil {
		return nil
	}
	return cfg.MCPServers
}

// claudeJSON reads the CLI's ~/.claude.json (in CLAUDE_CONFIG_DIR when
// that is set); nil when there is none.
func (a *Adapter) claudeJSON() []byte {
	if a.userConfig != nil {
		return a.userConfig()
	}
	path := filepath.Join(a.ConfigDirSet(), ".claude.json")
	if a.ConfigDirSet() == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		path = filepath.Join(home, ".claude.json")
	}
	b, _ := os.ReadFile(path)
	return b
}

// configDir is the CLI's config folder: CLAUDE_CONFIG_DIR, else ~/.claude.
func configDir() (string, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

// SharedMCP is the user's own servers a session is given, as their
// config has them (core.MCPSharer): user scope for an isolated session
// that shares them; for one that reads the user's settings, also the
// workdir's project in ~/.claude.json and its .mcp.json. An account's
// connectors aren't in any config, so a host can't replace them.
func (a *Adapter) SharedMCP(s core.LaunchSpec) []core.UserMCPServer {
	var raw map[string]json.RawMessage
	switch {
	case s.Isolated && !s.ShareMCP:
		return nil
	case s.Isolated:
		raw = UserMCP(a.claudeJSON())
	default:
		raw = userAndProjectMCP(a.claudeJSON(), s.Workdir)
		if b, err := os.ReadFile(filepath.Join(s.Workdir, ".mcp.json")); err == nil && s.Workdir != "" {
			var cfg struct {
				MCPServers map[string]json.RawMessage `json:"mcpServers"`
			}
			if json.Unmarshal(b, &cfg) == nil {
				for k, v := range cfg.MCPServers {
					if _, ok := raw[k]; !ok {
						raw[k] = v
					}
				}
			}
		}
	}
	return mcpconfig.Users(raw)
}
