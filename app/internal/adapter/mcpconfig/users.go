package mcpconfig

import (
	"encoding/json"
	"maps"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// Users reads the user's own servers from a CLI's config, by name, in
// name order: the endpoint (url, or serverUrl as the Antigravity CLI
// writes it) or the command and arguments.
func Users(raw map[string]json.RawMessage) []core.UserMCPServer {
	var out []core.UserMCPServer
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		var srv struct {
			Server
			ServerURL string `json:"serverUrl"`
		}
		if json.Unmarshal(raw[name], &srv) != nil {
			continue
		}
		if srv.URL == "" {
			srv.URL = srv.ServerURL
		}
		out = append(out, core.UserMCPServer{Name: name, Transport: srv.Transport(), URL: srv.URL, Command: srv.Command, Args: srv.Args})
	}
	return out
}

// Same says whether two servers are one: the same endpoint (scheme, host
// and path, a trailing slash and the host's case aside; headers, a token
// say, aside), or the same program with the same arguments.
func Same(a, b Server) bool {
	if a.Transport() != "stdio" || b.Transport() != "stdio" {
		ea, eb := endpoint(a.URL), endpoint(b.URL)
		return ea != "" && ea == eb
	}
	return a.Command != "" && program(a.Command) == program(b.Command) && slices.Equal(a.Args, b.Args)
}

func endpoint(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Host)
	if h, p, ok := strings.Cut(host, ":"); ok && (u.Scheme == "http" && p == "80" || u.Scheme == "https" && p == "443") {
		host = h
	}
	q := ""
	if u.RawQuery != "" {
		q = "?" + u.RawQuery
	}
	return strings.ToLower(u.Scheme) + "://" + host + strings.TrimRight(u.Path, "/") + q
}

// program is a command's program, without its folder or .exe.
func program(cmd string) string {
	base := strings.ToLower(filepath.Base(filepath.ToSlash(cmd)))
	return strings.TrimSuffix(base, ".exe")
}
