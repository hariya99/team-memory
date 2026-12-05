package mcp

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/hariya99/team-memory/internal/note"
)

// Tool arguments are plain structs. Their fields declare the input schema
// that tools/list advertises, so the schema and the decoder cannot drift:
//
//	json:"name"      the property name (required on every exported field)
//	desc:"..."       the property description
//	required:"true"  the property must be present in the call
//	enum:"key"       the allowed values, looked up in enums
//
// Supported field types are string, bool, int and []string.

// enums names the value lists that argument fields may refer to, so each
// list keeps a single source of truth.
var enums = map[string][]string{
	"noteType":     note.Types,
	"proposeScope": {"personal", "project"},
}

// objectSchema is a tool's inputSchema: a JSON Schema object with one
// property per argument.
type objectSchema struct {
	Type       string                 `json:"type"`
	Properties map[string]*propSchema `json:"properties"`
	Required   []string               `json:"required,omitempty"`
}

// propSchema is the JSON Schema of one argument.
type propSchema struct {
	Type        string      `json:"type"`
	Description string      `json:"description,omitempty"`
	Enum        []string    `json:"enum,omitempty"`
	Items       *propSchema `json:"items,omitempty"`
}

// schemaFor builds the input schema of an argument struct. It panics on a
// type it cannot describe: that is a programming error, caught by the tests.
func schemaFor(t reflect.Type) *objectSchema {
	if t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("mcp: tool arguments must be a struct, not %s", t))
	}
	s := &objectSchema{Type: "object", Properties: map[string]*propSchema{}}
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() || f.Anonymous {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			panic(fmt.Sprintf("mcp: %s.%s needs a json tag", t, f.Name))
		}
		p := &propSchema{Type: jsonType(t, f), Description: f.Tag.Get("desc")}
		if f.Type.Kind() == reflect.Slice {
			p.Items = &propSchema{Type: "string"}
		}
		if key := f.Tag.Get("enum"); key != "" {
			vals, ok := enums[key]
			if !ok {
				panic(fmt.Sprintf("mcp: %s.%s: unknown enum %q", t, f.Name, key))
			}
			p.Enum = vals
		}
		s.Properties[name] = p
		if f.Tag.Get("required") == "true" {
			s.Required = append(s.Required, name)
		}
	}
	return s
}

// jsonType returns the JSON Schema type for field f of struct t, and panics
// on a field type the schema cannot describe.
func jsonType(t reflect.Type, f reflect.StructField) string {
	switch f.Type.Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int:
		return "integer"
	case reflect.Slice:
		if f.Type.Elem().Kind() == reflect.String {
			return "array"
		}
	}
	panic(fmt.Sprintf("mcp: %s.%s: unsupported type %s", t, f.Name, f.Type))
}

// decodeArgs decodes a tool's raw JSON arguments into dst after checking that
// every argument the schema s requires is present and not null. Empty raw
// input is treated as an empty object, for tools called with no arguments.
// Whether a present value is acceptable (for example, not blank) is left to
// the tool.
func decodeArgs(raw json.RawMessage, s *objectSchema, dst any) error {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	var present map[string]json.RawMessage
	if err := json.Unmarshal(raw, &present); err != nil {
		return fmt.Errorf("arguments must be a JSON object: %w", err)
	}
	for _, name := range s.Required {
		if v, ok := present[name]; !ok || string(v) == "null" {
			return fmt.Errorf("%s is required", name)
		}
	}
	return json.Unmarshal(raw, dst)
}
