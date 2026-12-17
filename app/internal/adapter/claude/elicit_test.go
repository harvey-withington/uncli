package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// An MCP server's elicitation comes through as the CLI's control request
// (fixtures mcp-elicit-form, mcp-elicit-url), and the answer UNCLI encodes
// is the one the recording gave it, which the server got.
func TestElicitation(t *testing.T) {
	form := ofKind(parseFixture(t, "mcp-elicit-form"), core.EvElicitationAsked)
	if len(form) != 1 {
		t.Fatalf("%d elicitations, want 1", len(form))
	}
	f := decode[core.ElicitationAsked](t, form[0])
	if f.RequestID == "" || f.Server != "elicit" || f.Mode != core.ElicitForm || f.Message != "Which room should I book?" {
		t.Errorf("form = %+v", f)
	}
	if strings.Join(f.Order, ",") != "city,nights,breakfast,room" || !strings.Contains(string(f.Schema), `"required":["city","room"]`) {
		t.Errorf("schema = %s, order %v", f.Schema, f.Order)
	}

	link := ofKind(parseFixture(t, "mcp-elicit-url"), core.EvElicitationAsked)
	if len(link) != 1 {
		t.Fatalf("%d elicitations, want 1", len(link))
	}
	u := decode[core.ElicitationAsked](t, link[0])
	if u.Mode != core.ElicitURL || u.URL != "https://example.com/portal/confirm?booking=42" || u.ElicitationID != "booking-42" || len(u.Schema) != 0 {
		t.Errorf("link = %+v", u)
	}

	a := New(nil)
	for _, c := range []struct {
		name string
		ctl  core.Control
	}{
		{"mcp-elicit-form", core.Control{Kind: core.CtlElicitation, RequestID: "x", Answer: core.ElicitAccept,
			Content: map[string]any{"city": "Porto", "nights": 3, "breakfast": true, "room": "double"}}},
		{"mcp-elicit-decline", core.Control{Kind: core.CtlElicitation, RequestID: "x", Answer: core.ElicitDecline}},
		{"mcp-elicit-url", core.Control{Kind: core.CtlElicitation, RequestID: "x", Answer: core.ElicitAccept}},
	} {
		b, ok := a.EncodeControl(c.ctl)
		if !ok {
			t.Fatalf("%s: not encoded", c.name)
		}
		in, err := os.ReadFile(filepath.Join(fixtures, c.name+".in.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(in)), "\n")
		var got, want any
		_ = json.Unmarshal(b, &got)
		_ = json.Unmarshal([]byte(lines[len(lines)-1]), &want)
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(want)
		if string(gb) != string(wb) {
			t.Errorf("%s: encoded %s\nrecorded %s", c.name, gb, wb)
		}
	}
	for _, bad := range []core.Control{
		{Kind: core.CtlElicitation, Answer: core.ElicitAccept},
		{Kind: core.CtlElicitation, RequestID: "x", Answer: "maybe"},
	} {
		if _, ok := a.EncodeControl(bad); ok {
			t.Errorf("%+v should be refused", bad)
		}
	}
}

// A link's server saying the user finished there comes through as
// elicitation_complete (fixture mcp-elicit-complete); a request the CLI no
// longer waits on, withdrawn by its server or left when its call ended, as
// control_cancel_request (mcp-elicit-decided, mcp-elicit-ends).
func TestElicitationDoneAndWithdrawn(t *testing.T) {
	evs := parseFixture(t, "mcp-elicit-complete")
	asked := ofKind(evs, core.EvElicitationAsked)
	done := ofKind(evs, core.EvElicitationDone)
	if len(asked) != 1 || len(done) != 1 {
		t.Fatalf("%d asked, %d done", len(asked), len(done))
	}
	a, d := decode[core.ElicitationAsked](t, asked[0]), decode[core.ElicitationDone](t, done[0])
	if d.Server != "elicit" || d.ElicitationID == "" || d.ElicitationID != a.ElicitationID {
		t.Errorf("done %+v for %+v", d, a)
	}
	for _, name := range []string{"mcp-elicit-decided", "mcp-elicit-ends"} {
		evs := parseFixture(t, name)
		asked, gone := ofKind(evs, core.EvElicitationAsked), ofKind(evs, core.EvRequestWithdrawn)
		if len(asked) != 1 || len(gone) != 1 {
			t.Fatalf("%s: %d asked, %d withdrawn", name, len(asked), len(gone))
		}
		if w := decode[core.RequestWithdrawn](t, gone[0]); w.RequestID != decode[core.ElicitationAsked](t, asked[0]).RequestID {
			t.Errorf("%s: withdrew %q", name, w.RequestID)
		}
	}
}
