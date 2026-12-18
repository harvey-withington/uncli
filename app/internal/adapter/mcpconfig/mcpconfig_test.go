package mcpconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "a.json"), []byte(`{"mcpServers":{"a":{"command":"node","args":["a.mjs"]},"b":{"url":"https://old/mcp"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load([]string{"a.json", `{"mcpServers":{"b":{"type":"http","url":"https://new/mcp","headers":{"X":"1"}}}}`}, work)
	if err != nil {
		t.Fatal(err)
	}
	if got["a"].Transport() != "stdio" || got["a"].Args[0] != "a.mjs" {
		t.Errorf("a = %+v", got["a"])
	}
	// A later entry's server of the same name wins.
	if got["b"].URL != "https://new/mcp" || got["b"].Headers["X"] != "1" || got["b"].Transport() != "http" {
		t.Errorf("b = %+v", got["b"])
	}
	if (Server{URL: "https://x"}).Transport() != "http" || (Server{Type: "sse", URL: "https://x"}).Transport() != "sse" {
		t.Error("transport")
	}
	// A bad inline config's error doesn't repeat it (it may hold a token).
	if _, err := Load([]string{`{"mcpServers":{"b":{"headers":"Bearer secret"}}}`}, work); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v", err)
	}
	if _, err := Load([]string{"missing.json"}, work); err == nil {
		t.Error("a missing file was read")
	}
}
