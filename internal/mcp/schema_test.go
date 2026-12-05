package mcp

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hariya99/team-memory/internal/note"
)

// Every tool's argument struct must produce a valid schema. schemaFor
// panics on a bad tag, so this fails when a new tool is declared wrongly.
func TestToolsetSchemas(t *testing.T) {
	seen := map[string]bool{}
	for _, tl := range toolset {
		if seen[tl.name] {
			t.Errorf("duplicate tool %q", tl.name)
		}
		seen[tl.name] = true
		if tl.description == "" {
			t.Errorf("%s: missing description", tl.name)
		}
		s := tl.handler.schema()
		for _, r := range s.Required {
			if _, ok := s.Properties[r]; !ok {
				t.Errorf("%s: required %q is not a property", tl.name, r)
			}
		}
	}
}

func TestSchemaFor(t *testing.T) {
	type args struct {
		Name   string   `json:"name" required:"true" desc:"who"`
		Count  int      `json:"count"`
		On     bool     `json:"on"`
		Tags   []string `json:"tags"`
		Kind   string   `json:"kind" enum:"noteType"`
		hidden string
	}
	got := schemaFor(reflect.TypeFor[args]())
	want := &objectSchema{
		Type: "object",
		Properties: map[string]*propSchema{
			"name":  {Type: "string", Description: "who"},
			"count": {Type: "integer"},
			"on":    {Type: "boolean"},
			"tags":  {Type: "array", Items: &propSchema{Type: "string"}},
			"kind":  {Type: "string", Enum: note.Types},
		},
		Required: []string{"name"},
	}
	if !reflect.DeepEqual(got, want) {
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		t.Fatalf("schema mismatch\n got %s\nwant %s", g, w)
	}
}

func TestSchemaForRejectsBadTags(t *testing.T) {
	cases := map[string]any{
		"no json tag": struct{ A string }{},
		"unknown enum": struct {
			A string `json:"a" enum:"nope"`
		}{},
		"unsupported type": struct {
			A float64 `json:"a"`
		}{},
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected a panic")
				}
			}()
			schemaFor(reflect.TypeOf(v))
		})
	}
}

func TestDecodeArgs(t *testing.T) {
	s := schemaFor(reflect.TypeFor[feedbackArgs]())
	var a feedbackArgs
	for raw, wantErr := range map[string]string{
		`{"id":"x","helpful":false}`: "",
		`{"id":"x"}`:                 "helpful is required",
		`{"id":null,"helpful":true}`: "id is required",
		``:                           "id is required",
		`[1]`:                        "must be a JSON object",
	} {
		err := decodeArgs(json.RawMessage(raw), s, &a)
		if wantErr == "" && err != nil || wantErr != "" && (err == nil || !strings.Contains(err.Error(), wantErr)) {
			t.Errorf("%q: got error %v, want %q", raw, err, wantErr)
		}
	}
}

func TestEnumsComeFromNotePackage(t *testing.T) {
	if !slices.Equal(enums["noteType"], note.Types) {
		t.Fatal("noteType enum must be note.Types")
	}
}
