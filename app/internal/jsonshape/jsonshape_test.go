package jsonshape

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestObject(t *testing.T) {
	for schema, ok := range map[string]bool{
		`{"type":"object"}`:                 true,
		`{"type":["object"]}`:               true,
		`{"type":"array"}`:                  false,
		`{"type":["object","null"]}`:        false,
		`{"properties":{}}`:                 false,
		`{"type":"object","required":"no"}`: false,
		`not JSON`:                          false,
	} {
		if err := Object(json.RawMessage(schema)); (err == nil) != ok {
			t.Errorf("%s: %v", schema, err)
		}
	}
}

func TestCheck(t *testing.T) {
	const schema = `{"type":"object","required":["name","n"],"additionalProperties":false,"properties":{
		"name":{"type":"string"},
		"n":{"type":"integer"},
		"size":{"type":["number","null"]},
		"kind":{"enum":["a","b",3]},
		"v":{"const":1},
		"tags":{"type":"array","items":{"type":"string"}},
		"who":{"anyOf":[{"type":"string"},{"type":"object","required":["id"]}]},
		"open":{"type":"object","properties":{"yes":{"type":"boolean"}}}}}`
	for _, c := range []struct{ value, want string }{
		{`{"name":"x","n":2}`, ""},
		{`{"name":"x","n":2.0,"size":null,"kind":3,"v":1,"tags":["a"],"who":{"id":1},"open":{"yes":true,"more":1}}`, ""},
		{`[]`, "the answer must be of type object"},
		{`{"name":"x"}`, `the answer has no "n"`},
		{`{"name":"x","n":2.5}`, `"n" must be of type integer`},
		{`{"name":null,"n":2}`, `"name" must be of type string`},
		{`{"name":"x","n":2,"size":"big"}`, `"size" must be of type number or null`},
		{`{"name":"x","n":2,"kind":"c"}`, `"kind" must be one of ["a","b",3]`},
		{`{"name":"x","n":2,"v":2}`, `"v" must be 1`},
		{`{"name":"x","n":2,"tags":["a",1]}`, `"tags"[1] must be of type string`},
		{`{"name":"x","n":2,"who":{}}`, `"who" fits none`},
		{`{"name":"x","n":2,"open":{"yes":"no"}}`, `"yes" must be of type boolean`},
		{`{"name":"x","n":2,"extra":1}`, `the answer has "extra", which isn't in the schema`},
		{`{"name":`, "unexpected end"},
	} {
		err := Check(json.RawMessage(schema), json.RawMessage(c.value))
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, want %q", c.value, err, c.want)
		}
	}
}
