// Package mcpconfig reads the MCP server configs UNCLI hands a CLI
// (core.LaunchSpec.MCPConfig: a profile's files, a host's servers), so a
// CLI that doesn't take Claude Code's --mcp-config can be given the same
// servers in its own form.
package mcpconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Server is one MCP server: a command run over stdio, or an HTTP endpoint.
type Server struct {
	Type    string            `json:"type,omitempty"` // stdio, http or sse; "" is stdio with a command, http with a URL
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Transport is the server's: stdio, http or sse.
func (s Server) Transport() string {
	switch {
	case s.Type != "":
		return s.Type
	case s.URL != "":
		return "http"
	}
	return "stdio"
}

// Load reads each entry, inline JSON ({"mcpServers": {...}}) or a file
// holding it (a relative path is from workdir), into one set by name; a
// later entry's server replaces an earlier one's of the same name, as
// later --mcp-config values do.
func Load(entries []string, workdir string) (map[string]Server, error) {
	out := map[string]Server{}
	for _, e := range entries {
		b := []byte(e)
		if !strings.HasPrefix(strings.TrimSpace(e), "{") {
			path := e
			if !filepath.IsAbs(path) && workdir != "" {
				path = filepath.Join(workdir, path)
			}
			var err error
			if b, err = os.ReadFile(path); err != nil {
				return nil, fmt.Errorf("reading the MCP config %s: %w", e, err)
			}
		}
		servers, err := Parse(b)
		if err != nil {
			return nil, fmt.Errorf("reading the MCP config %s: %w", shorten(e), err)
		}
		for name, s := range servers {
			out[name] = s
		}
	}
	return out, nil
}

// Parse reads one config ({"mcpServers": {name: server}}).
func Parse(b []byte) (map[string]Server, error) {
	var cfg struct {
		MCPServers map[string]Server `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, err
	}
	return cfg.MCPServers, nil
}

// shorten keeps an inline config (which may hold a token) out of errors.
func shorten(e string) string {
	if strings.HasPrefix(strings.TrimSpace(e), "{") {
		return "given inline"
	}
	return e
}
