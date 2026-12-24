package mcpconfig

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
)

// Commands a Linux container can run for an MCP server; anything else
// (a Windows program, a path on Windows) can't start there.
var linuxCommands = map[string]bool{"npx": true, "node": true, "uvx": true, "uv": true, "python": true, "python3": true, "bunx": true, "deno": true, "pipx": true}

var windowsPathRE = regexp.MustCompile(`(?i)(^|[\s"'=])[a-z]:[\\/]|\\\\`)

// ForLinux is a server as a Linux container can use it: one at a URL as it
// is, and a command such as npx or uvx whose arguments name no Windows path
// (a Windows "cmd /c npx …" wrapper is unwrapped). false: it can't run there.
func ForLinux(raw json.RawMessage) (json.RawMessage, bool) {
	var s map[string]any
	if json.Unmarshal(raw, &s) != nil {
		return nil, false
	}
	for _, k := range []string{"url", "serverUrl"} { // serverUrl: as the Antigravity CLI writes it
		if u, _ := s[k].(string); u != "" {
			return raw, true // http or sse: reachable from anywhere the network is
		}
	}
	cmd, _ := s["command"].(string)
	args, _ := s["args"].([]any)
	if strings.EqualFold(strings.TrimSuffix(strings.ToLower(filepath.Base(cmd)), ".exe"), "cmd") && len(args) >= 2 {
		if a, _ := args[0].(string); strings.EqualFold(a, "/c") {
			cmd, _ = args[1].(string)
			args = args[2:]
		}
	}
	name := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(filepath.Base(filepath.ToSlash(cmd))), ".cmd"), ".exe")
	if !linuxCommands[name] {
		return nil, false
	}
	for _, a := range args {
		if str, _ := a.(string); windowsPathRE.MatchString(str) {
			return nil, false
		}
	}
	if env, _ := s["env"].(map[string]any); env != nil {
		for _, v := range env {
			if str, _ := v.(string); windowsPathRE.MatchString(str) {
				return nil, false
			}
		}
	}
	s["command"], s["args"] = name, args
	if s["args"] == nil {
		s["args"] = []any{}
	}
	b, err := json.Marshal(s)
	return b, err == nil
}

// LinuxOnly keeps the servers a Linux container can use, and names the rest.
func LinuxOnly(servers map[string]Server) (map[string]Server, []string) {
	out, skipped := map[string]Server{}, []string{}
	for name, s := range servers {
		raw, err := json.Marshal(s)
		if err != nil {
			continue
		}
		var kept Server
		if b, ok := ForLinux(raw); ok && json.Unmarshal(b, &kept) == nil {
			out[name] = kept
		} else {
			skipped = append(skipped, name)
		}
	}
	return out, skipped
}
