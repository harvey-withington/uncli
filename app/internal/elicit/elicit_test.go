package elicit

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// The schema the fixture mcp-elicit-form recorded, as the CLI passed it on.
const recorded = `{"type":"object","properties":{"city":{"type":"string","title":"City","description":"Where to stay","minLength":2},"nights":{"type":"integer","title":"Nights","minimum":1,"maximum":14,"default":2},"breakfast":{"type":"boolean","title":"Breakfast","default":false},"room":{"type":"string","title":"Room","oneOf":[{"const":"single","title":"Single"},{"const":"double","title":"Double"}]}},"required":["city","room"]}`

func f(v float64) *float64 { return &v }

func TestParseRecorded(t *testing.T) {
	got, err := Parse(json.RawMessage(recorded), []string{"city", "nights", "breakfast", "room"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Field{
		{Name: "city", Title: "City", Description: "Where to stay", Kind: Text, Required: true, Min: f(2)},
		{Name: "nights", Title: "Nights", Kind: Integer, Default: 2.0, Min: f(1), Max: f(14)},
		{Name: "breakfast", Title: "Breakfast", Kind: Boolean, Default: false},
		{Name: "room", Title: "Room", Kind: Choice, Required: true, Options: []Option{{"single", "Single"}, {"double", "Double"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fields =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseEveryKind(t *testing.T) {
	schema := `{"type":"object","properties":{
		"z":{"type":"string","format":"email"},
		"size":{"type":"string","enum":["s","m"],"enumNames":["Small","Medium"]},
		"plain":{"type":"string","enum":["a"]},
		"tags":{"type":"array","items":{"type":"string","enum":["x","y"]},"minItems":1},
		"titled":{"type":"array","items":{"anyOf":[{"const":"p","title":"P"}]}},
		"ratio":{"type":"number"}
	}}`
	got, err := Parse(json.RawMessage(schema), []string{"ratio", "gone"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range got {
		names = append(names, x.Name+":"+x.Kind)
	}
	// The CLI's order first (a name it gives that isn't there skipped), then the rest by name.
	if strings.Join(names, " ") != "ratio:number plain:choice size:choice tags:choices titled:choices z:text" {
		t.Errorf("fields = %v", names)
	}
	if got[2].Options[1] != (Option{"m", "Medium"}) || got[1].Options[0] != (Option{"a", "a"}) || got[4].Options[0] != (Option{"p", "P"}) {
		t.Errorf("options = %+v %+v %+v", got[1].Options, got[2].Options, got[4].Options)
	}
	if got[5].Format != Email || *got[3].Min != 1 {
		t.Errorf("z = %+v, tags = %+v", got[5], got[3])
	}
	if fs, err := Parse(nil, nil); err != nil || len(fs) != 0 {
		t.Errorf("no schema = %v, %v", fs, err)
	}
}

// A form with a field it can't show isn't shown at all: it can only be declined.
func TestParseRefusesWhatAFormCantHold(t *testing.T) {
	for _, s := range []string{
		`{"type":"object","properties":{"a":{"type":"object"}}}`,
		`{"type":"object","properties":{"a":{"type":"array","items":{"type":"string"}}}}`,
		`{"type":"object","properties":{"a":{"type":"string","format":"ipv4"}}}`,
		`{"type":"array"}`,
		`not json`,
	} {
		if _, err := Parse(json.RawMessage(s), nil); err == nil {
			t.Errorf("%s: parsed", s)
		}
	}
}

func TestCheck(t *testing.T) {
	fields, _ := Parse(json.RawMessage(recorded), nil)
	got, err := Check(fields, map[string]any{"city": "Porto", "nights": 3.0, "breakfast": false, "room": "double", "extra": "dropped"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[string]any{"city": "Porto", "nights": int64(3), "breakfast": false, "room": "double"}) {
		t.Errorf("checked = %#v", got)
	}
	// Optional fields left empty are left out.
	got, err = Check(fields, map[string]any{"city": "Porto", "nights": "", "room": "single"})
	if err != nil || len(got) != 2 {
		t.Errorf("optional left out = %#v, %v", got, err)
	}
	for _, c := range []struct {
		content map[string]any
		want    string
	}{
		{map[string]any{"room": "single"}, "City is required"},
		{map[string]any{"city": "  ", "room": "single"}, "City is required"},
		{map[string]any{"city": "P", "room": "single"}, "City: must have at least 2 characters"},
		{map[string]any{"city": "Porto", "room": "suite"}, "Room: must be one of the choices"},
		{map[string]any{"city": "Porto", "room": "single", "nights": 2.5}, "Nights: must be a whole number"},
		{map[string]any{"city": "Porto", "room": "single", "nights": 15.0}, "Nights: must be at most 14"},
		{map[string]any{"city": "Porto", "room": "single", "nights": "3"}, "Nights: must be a number"},
		{map[string]any{"city": "Porto", "room": "single", "breakfast": "yes"}, "Breakfast: must be yes or no"},
	} {
		if _, err := Check(fields, c.content); err == nil || err.Error() != c.want {
			t.Errorf("%v: err = %v, want %q", c.content, err, c.want)
		}
	}
	if _, err := Check(fields, map[string]any{}); !errors.Is(err, ErrMissing) {
		t.Errorf("missing = %v", err)
	}
}

func TestCheckFormatsAndChoices(t *testing.T) {
	min := f(1)
	fields := []Field{
		{Name: "mail", Title: "Mail", Kind: Text, Format: Email},
		{Name: "site", Title: "Site", Kind: Text, Format: URI},
		{Name: "day", Title: "Day", Kind: Text, Format: Date},
		{Name: "at", Title: "At", Kind: Text, Format: DateTime},
		{Name: "tags", Title: "Tags", Kind: Choices, Min: min, Options: []Option{{"x", "X"}, {"y", "Y"}}},
	}
	ok := map[string]any{"mail": "a@b.co", "site": "https://example.com", "day": "2026-12-17", "at": "2026-12-17T10:00:00Z", "tags": []any{"x", "y"}}
	got, err := Check(fields, ok)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got["tags"], []string{"x", "y"}) {
		t.Errorf("tags = %#v", got["tags"])
	}
	for k, bad := range map[string]any{"mail": "nope", "site": "example.com", "day": "17/12/2026", "at": "2026-12-17", "tags": []any{"z"}} {
		c := map[string]any{}
		for kk, v := range ok {
			c[kk] = v
		}
		c[k] = bad
		if _, err := Check(fields, c); err == nil {
			t.Errorf("%s = %v passed", k, bad)
		}
	}
}
