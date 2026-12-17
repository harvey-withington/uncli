// Package elicit reads the forms MCP servers ask the user to fill in
// (elicitation's requested schema, a restricted JSON schema: an object of
// flat fields) and checks the user's answers against them. Decision 0043.
package elicit

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Kinds of field.
const (
	Text    = "text"    // a string, maybe of a Format
	Number  = "number"  // any number
	Integer = "integer" // a whole number
	Boolean = "boolean" // yes or no
	Choice  = "choice"  // one of Options
	Choices = "choices" // any of Options
)

// Formats a text field may have.
const (
	Email    = "email"
	URI      = "uri"
	Date     = "date"
	DateTime = "date-time"
)

// Field is one thing a form asks for.
type Field struct {
	Name        string `json:"name"`  // its key in the answer
	Title       string `json:"title"` // what to call it (the name, if the server gave none)
	Description string `json:"description,omitempty"`
	Kind        string `json:"kind"`
	Format      string `json:"format,omitempty"` // Text: Email, URI, Date or DateTime
	Required    bool   `json:"required"`
	Default     any    `json:"default,omitempty"`
	// Min and Max bound a number's value, a text's length or how many
	// Choices are picked.
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Options []Option `json:"options,omitempty"` // Choice and Choices
}

// Option is one of a choice's values, and what to call it.
type Option struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

type prop struct {
	Type        string          `json:"type"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Format      string          `json:"format"`
	Default     json.RawMessage `json:"default"`
	Minimum     *float64        `json:"minimum"`
	Maximum     *float64        `json:"maximum"`
	MinLength   *float64        `json:"minLength"`
	MaxLength   *float64        `json:"maxLength"`
	MinItems    *float64        `json:"minItems"`
	MaxItems    *float64        `json:"maxItems"`
	Enum        []string        `json:"enum"`
	EnumNames   []string        `json:"enumNames"` // the older way of titling an enum's values
	OneOf       []titled        `json:"oneOf"`
	AnyOf       []titled        `json:"anyOf"`
	Items       *prop           `json:"items"`
}

type titled struct {
	Const string `json:"const"`
	Title string `json:"title"`
}

// Parse reads a requested schema into its fields, in order (the CLI's
// order, then any it left out, by name). A schema it can't show, one with
// a field that isn't flat, is an error: the request can only be declined.
func Parse(schema json.RawMessage, order []string) ([]Field, error) {
	var s struct {
		Type       string          `json:"type"`
		Properties map[string]prop `json:"properties"`
		Required   []string        `json:"required"`
	}
	if len(schema) == 0 {
		return []Field{}, nil
	}
	if err := json.Unmarshal(schema, &s); err != nil {
		return nil, fmt.Errorf("the form can't be read: %w", err)
	}
	if s.Type != "" && s.Type != "object" {
		return nil, fmt.Errorf("the form is a %s, not a set of fields", s.Type)
	}
	names := slices.DeleteFunc(slices.Clone(order), func(n string) bool { _, ok := s.Properties[n]; return !ok })
	var rest []string
	for n := range s.Properties {
		if !slices.Contains(names, n) {
			rest = append(rest, n)
		}
	}
	slices.Sort(rest)
	names = slices.Compact(append(names, rest...))
	fields := make([]Field, 0, len(names))
	for _, n := range names {
		f, err := field(n, s.Properties[n])
		if err != nil {
			return nil, err
		}
		f.Required = slices.Contains(s.Required, n)
		fields = append(fields, f)
	}
	return fields, nil
}

func field(name string, p prop) (Field, error) {
	f := Field{Name: name, Title: p.Title, Description: p.Description}
	if f.Title == "" {
		f.Title = name
	}
	if len(p.Default) > 0 {
		_ = json.Unmarshal(p.Default, &f.Default)
	}
	switch p.Type {
	case "string":
		switch {
		case len(p.OneOf) > 0 || len(p.AnyOf) > 0:
			f.Kind, f.Options = Choice, options(append(p.OneOf, p.AnyOf...))
		case len(p.Enum) > 0:
			f.Kind, f.Options = Choice, enum(p.Enum, p.EnumNames)
		default:
			f.Kind, f.Min, f.Max = Text, p.MinLength, p.MaxLength
			switch p.Format {
			case "", Email, URI, Date, DateTime:
				f.Format = p.Format
			default:
				return Field{}, fmt.Errorf("%s: format %q isn't one a form takes", name, p.Format)
			}
		}
	case "number", "integer":
		f.Kind, f.Min, f.Max = Number, p.Minimum, p.Maximum
		if p.Type == "integer" {
			f.Kind = Integer
		}
	case "boolean":
		f.Kind = Boolean
	case "array":
		if p.Items == nil {
			return Field{}, fmt.Errorf("%s: a list that says nothing of its items", name)
		}
		switch {
		case len(p.Items.AnyOf) > 0 || len(p.Items.OneOf) > 0:
			f.Options = options(append(p.Items.AnyOf, p.Items.OneOf...))
		case len(p.Items.Enum) > 0:
			f.Options = enum(p.Items.Enum, p.Items.EnumNames)
		default:
			return Field{}, fmt.Errorf("%s: a list that isn't of choices", name)
		}
		f.Kind, f.Min, f.Max = Choices, p.MinItems, p.MaxItems
	default:
		return Field{}, fmt.Errorf("%s: a field of type %q isn't one a form takes", name, p.Type)
	}
	return f, nil
}

func options(ts []titled) []Option {
	out := make([]Option, 0, len(ts))
	for _, t := range ts {
		title := t.Title
		if title == "" {
			title = t.Const
		}
		out = append(out, Option{Value: t.Const, Title: title})
	}
	return out
}

func enum(values, names []string) []Option {
	out := make([]Option, 0, len(values))
	for i, v := range values {
		title := v
		if i < len(names) && names[i] != "" {
			title = names[i]
		}
		out = append(out, Option{Value: v, Title: title})
	}
	return out
}

// ErrMissing is a required field left empty.
var ErrMissing = errors.New("is required")

// Check is the user's answer as the server is sent it: each field's value
// of its kind (a whole number as an integer), within its bounds; fields the
// form doesn't have, and empty optional ones, left out.
func Check(fields []Field, content map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, f := range fields {
		v := content[f.Name]
		if empty(v) {
			if f.Required {
				return nil, fmt.Errorf("%s %w", f.Title, ErrMissing)
			}
			continue
		}
		got, err := value(f, v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Title, err)
		}
		out[f.Name] = got
	}
	return out, nil
}

// empty is no answer: nothing, blank text, or no choices picked (false is
// an answer).
func empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	}
	return false
}

func value(f Field, v any) (any, error) {
	within := func(n float64, what string) error {
		if f.Min != nil && n < *f.Min {
			return fmt.Errorf("%s at least %v", what, *f.Min)
		}
		if f.Max != nil && n > *f.Max {
			return fmt.Errorf("%s at most %v", what, *f.Max)
		}
		return nil
	}
	switch f.Kind {
	case Text:
		s, ok := v.(string)
		if !ok {
			return nil, errors.New("must be text")
		}
		if err := within(float64(len([]rune(s))), "must have"); err != nil {
			return nil, fmt.Errorf("%w characters", err)
		}
		if err := format(f.Format, s); err != nil {
			return nil, err
		}
		return s, nil
	case Number, Integer:
		n, ok := number(v)
		if !ok {
			return nil, errors.New("must be a number")
		}
		if err := within(n, "must be"); err != nil {
			return nil, err
		}
		if f.Kind == Integer {
			if n != math.Trunc(n) {
				return nil, errors.New("must be a whole number")
			}
			return int64(n), nil
		}
		return n, nil
	case Boolean:
		b, ok := v.(bool)
		if !ok {
			return nil, errors.New("must be yes or no")
		}
		return b, nil
	case Choice:
		s, ok := v.(string)
		if !ok || !slices.ContainsFunc(f.Options, func(o Option) bool { return o.Value == s }) {
			return nil, errors.New("must be one of the choices")
		}
		return s, nil
	case Choices:
		var picked []string
		switch l := v.(type) {
		case []string:
			picked = l
		case []any:
			for _, x := range l {
				s, ok := x.(string)
				if !ok {
					return nil, errors.New("must be among the choices")
				}
				picked = append(picked, s)
			}
		default:
			return nil, errors.New("must be a list of choices")
		}
		for _, s := range picked {
			if !slices.ContainsFunc(f.Options, func(o Option) bool { return o.Value == s }) {
				return nil, errors.New("must be among the choices")
			}
		}
		if err := within(float64(len(picked)), "must pick"); err != nil {
			return nil, err
		}
		if picked == nil {
			picked = []string{}
		}
		return picked, nil
	}
	return nil, fmt.Errorf("a field of kind %q", f.Kind)
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func format(f, s string) error {
	switch f {
	case Email:
		if a, err := mail.ParseAddress(s); err != nil || a.Address != s {
			return errors.New("must be an email address")
		}
	case URI:
		if u, err := url.Parse(s); err != nil || u.Scheme == "" {
			return errors.New("must be a full address (with https:// or the like)")
		}
	case Date:
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return errors.New("must be a date (YYYY-MM-DD)")
		}
	case DateTime:
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			return errors.New("must be a date and time")
		}
	}
	return nil
}
