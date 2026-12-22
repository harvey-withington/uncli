package mcpconfig

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// The user's servers are read from a CLI's config, in name order, its
// endpoint wherever the CLI keeps it.
func TestUsers(t *testing.T) {
	got := Users(map[string]json.RawMessage{
		"web":   json.RawMessage(`{"type":"http","url":"https://a.example/mcp"}`),
		"agy":   json.RawMessage(`{"serverUrl":"https://b.example/mcp","disabled":false}`),
		"notes": json.RawMessage(`{"command":"node","args":["notes.mjs"]}`),
		"bad":   json.RawMessage(`[]`),
	})
	want := []core.UserMCPServer{
		{Name: "agy", Transport: "http", URL: "https://b.example/mcp"},
		{Name: "notes", Transport: "stdio", Command: "node", Args: []string{"notes.mjs"}},
		{Name: "web", Transport: "http", URL: "https://a.example/mcp"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("users = %+v", got)
	}
}

func TestSame(t *testing.T) {
	for _, c := range []struct {
		a, b Server
		same bool
	}{
		{Server{URL: "http://127.0.0.1:9870/mcp"}, Server{URL: "http://127.0.0.1:9870/mcp/"}, true},
		{Server{URL: "http://127.0.0.1:9870/mcp"}, Server{URL: "http://127.0.0.1:9871/mcp"}, false},
		{Server{URL: "http://x/mcp?board=1"}, Server{URL: "http://x/mcp?board=2"}, false},
		{Server{URL: "http://x/mcp"}, Server{Command: "x"}, false},
		{Server{Command: "npx", Args: []string{"a"}}, Server{Command: "npx", Args: []string{"b"}}, false},
		{Server{URL: "not a url"}, Server{URL: "not a url"}, false},
	} {
		if Same(c.a, c.b) != c.same {
			t.Errorf("Same(%+v, %+v) = %v", c.a, c.b, !c.same)
		}
	}
}
