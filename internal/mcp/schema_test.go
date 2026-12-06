package mcp

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/hariya99/team-memory/internal/note"
)

// Every tool's argument struct must produce a valid schema. inputSchema
// panics on a bad type or enum key, so building each tool's registration
// fails the test when a new tool is declared wrongly.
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
	}
	(&Server{}).newSDKServer()
}

func TestInputSchema(t *testing.T) {
	type args struct {
		Name   string   `json:"name" jsonschema:"who"`
		Count  int      `json:"count,omitempty"`
		On     bool     `json:"on,omitempty"`
		Tags   []string `json:"tags,omitempty"`
		Kind   string   `json:"kind,omitempty" enum:"noteType"`
		hidden string
	}
	raw, _ := json.Marshal(inputSchema[args]())
	want := `{"type":"object","required":["name"],"properties":{"name":{"type":"string","description":"who"},"count":{"type":"integer"},"on":{"type":"boolean"},"tags":{"type":["null","array"],"items":{"type":"string"}},"kind":{"type":"string","enum":["business-rule","decision","gotcha","playbook","reference"]}}}`
	var got, exp any
	json.Unmarshal(raw, &got)
	json.Unmarshal([]byte(want), &exp)
	if !reflect.DeepEqual(got, exp) {
		t.Fatalf("schema mismatch\n got %s\nwant %s", raw, want)
	}
}

func TestInputSchemaRejectsUnknownEnum(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	inputSchema[struct {
		A string `json:"a" enum:"nope"`
	}]()
}

func TestEnumsComeFromNotePackage(t *testing.T) {
	if !slices.Equal(enums["noteType"], note.Types) {
		t.Fatal("noteType enum must be note.Types")
	}
}
