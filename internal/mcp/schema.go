package mcp

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/hariya99/team-memory/internal/note"
)

// Tool arguments are plain structs, and the input schema that tools/list
// advertises is inferred from them by the SDK's schema package, so the
// schema and the decoder cannot drift:
//
//	json:"name"            a required property
//	json:"name,omitempty"  an optional property
//	jsonschema:"..."       the property description
//	enum:"key"             the allowed values, looked up in enums
//
// The SDK validates every call against the schema before the tool runs.

// enums names the value lists that argument fields may refer to, so each
// list keeps a single source of truth.
var enums = map[string][]string{
	"noteType":     note.Types,
	"proposeScope": {"personal", "project"},
}

// inputSchema returns the input schema for argument struct A: the inferred
// schema, with enum values filled in from enums. Unlike the inferred default,
// it accepts properties A does not declare, which are ignored: an agent that
// passes an extra argument still gets its answer. It panics on a type it
// cannot describe or an unknown enum key: those are programming errors,
// caught by the tests.
func inputSchema[A any]() *jsonschema.Schema {
	s, err := jsonschema.For[A](nil)
	if err != nil {
		panic(fmt.Sprintf("mcp: schema for %T: %v", *new(A), err))
	}
	s.AdditionalProperties = nil
	t := reflect.TypeFor[A]()
	for _, f := range reflect.VisibleFields(t) {
		key := f.Tag.Get("enum")
		if key == "" {
			continue
		}
		vals, ok := enums[key]
		if !ok {
			panic(fmt.Sprintf("mcp: %s.%s: unknown enum %q", t, f.Name, key))
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		for _, v := range vals {
			s.Properties[name].Enum = append(s.Properties[name].Enum, v)
		}
	}
	return s
}
