// Package jsonshape checks a model's JSON against a JSON Schema: the parts
// a schema for a model's answer uses (types, properties, required, items,
// enum, const, additionalProperties, anyOf). Others are ignored, not
// refused.
package jsonshape

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
)

type schema struct {
	Type       types             `json:"type"`
	Properties map[string]schema `json:"properties"`
	Required   []string          `json:"required"`
	Items      *schema           `json:"items"`
	Enum       []any             `json:"enum"`
	Const      json.RawMessage   `json:"const"`
	AnyOf      []schema          `json:"anyOf"`
	Additional json.RawMessage   `json:"additionalProperties"`
}

// types is "type": one name or several.
type types []string

func (t *types) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*t = types{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(t))
}

// Object fails unless raw is a schema of an object.
func Object(raw json.RawMessage) error {
	var s schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("it isn't a JSON Schema: %w", err)
	}
	if len(s.Type) != 1 || s.Type[0] != "object" {
		return errors.New(`it must be of an object ("type": "object")`)
	}
	return nil
}

// Check says what's wrong with a value, and where; nil when it fits.
func Check(rawSchema, value json.RawMessage) error {
	var s schema
	if err := json.Unmarshal(rawSchema, &s); err != nil {
		return err
	}
	var v any
	if err := json.Unmarshal(value, &v); err != nil {
		return err
	}
	return s.check("the answer", v)
}

func (s schema) check(at string, v any) error {
	if len(s.Type) > 0 && !slices.ContainsFunc(s.Type, func(t string) bool { return is(t, v) }) {
		return fmt.Errorf("%s must be of type %s", at, strings.Join(s.Type, " or "))
	}
	if len(s.Enum) > 0 && !slices.ContainsFunc(s.Enum, func(e any) bool { return reflect.DeepEqual(e, v) }) {
		b, _ := json.Marshal(s.Enum)
		return fmt.Errorf("%s must be one of %s", at, b)
	}
	if len(s.Const) > 0 {
		var c any
		if json.Unmarshal(s.Const, &c) == nil && !reflect.DeepEqual(c, v) {
			return fmt.Errorf("%s must be %s", at, s.Const)
		}
	}
	if len(s.AnyOf) > 0 && !slices.ContainsFunc(s.AnyOf, func(o schema) bool { return o.check(at, v) == nil }) {
		return fmt.Errorf("%s fits none of the forms it may have", at)
	}
	switch v := v.(type) {
	case []any:
		if s.Items != nil {
			for i, item := range v {
				if err := s.Items.check(fmt.Sprintf("%s[%d]", at, i), item); err != nil {
					return err
				}
			}
		}
	case map[string]any:
		return s.checkObject(at, v)
	}
	return nil
}

func (s schema) checkObject(at string, v map[string]any) error {
	for _, k := range s.Required {
		if _, ok := v[k]; !ok {
			return fmt.Errorf("%s has no %q", at, k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(v)) {
		p, known := s.Properties[k]
		if !known {
			if bytes.Equal(bytes.TrimSpace(s.Additional), []byte("false")) {
				return fmt.Errorf("%s has %q, which isn't in the schema", at, k)
			}
			continue
		}
		if err := p.check(fmt.Sprintf("%q", k), v[k]); err != nil {
			return err
		}
	}
	return nil
}

func is(t string, v any) bool {
	switch v := v.(type) {
	case nil:
		return t == "null"
	case bool:
		return t == "boolean"
	case string:
		return t == "string"
	case float64:
		return t == "number" || t == "integer" && v == math.Trunc(v)
	case []any:
		return t == "array"
	case map[string]any:
		return t == "object"
	}
	return false
}
