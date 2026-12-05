package mcp

import (
	"bufio"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hariya99/team-memory/internal/app"
	"github.com/hariya99/team-memory/internal/store"
)

func roundTrip(t *testing.T, s *Server, reqs ...string) []map[string]any {
	t.Helper()
	var out strings.Builder
	if err := s.Serve(strings.NewReader(strings.Join(reqs, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var resps []map[string]any
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("bad response %q: %v", sc.Text(), err)
		}
		resps = append(resps, m)
	}
	return resps
}

func server(t *testing.T, readOnly bool) *Server {
	abs, _ := filepath.Abs("../../examples/acme-shop/knowledge")
	cfg := &store.Config{ProjectDir: abs, PersonalDir: t.TempDir(), StateDir: t.TempDir()}
	return &Server{App: &app.App{Cfg: cfg, Warn: func(string) {}}, ReadOnly: readOnly, Version: "test"}
}

func text(m map[string]any) string {
	c := m["result"].(map[string]any)["content"].([]any)[0].(map[string]any)
	return c["text"].(string)
}

func TestProtocol(t *testing.T) {
	rs := roundTrip(t, server(t, false),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search","arguments":{"query":"duplicate webhook events from the payment provider"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"read","arguments":{"id":"payments/webhooks-arrive-more-than-once"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"read","arguments":{"id":"nope"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"bogus"}`,
		`not json`,
	)
	if len(rs) != 7 {
		t.Fatalf("expected 7 responses (notification gets none), got %d", len(rs))
	}
	if rs[0]["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatalf("initialize: %v", rs[0])
	}
	tools := rs[1]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 5 {
		t.Fatalf("expected 5 tools, got %d", len(tools))
	}
	if !strings.Contains(text(rs[2]), "1. payments/webhooks-arrive-more-than-once") {
		t.Fatalf("search: %s", text(rs[2]))
	}
	if !strings.Contains(text(rs[3]), "processed_webhooks") {
		t.Fatalf("read: %s", text(rs[3]))
	}
	if rs[4]["result"].(map[string]any)["isError"] != true {
		t.Fatalf("missing note should be a tool error: %v", rs[4])
	}
	if rs[5]["error"].(map[string]any)["code"].(float64) != -32601 {
		t.Fatalf("unknown method: %v", rs[5])
	}
	if rs[6]["error"].(map[string]any)["code"].(float64) != -32700 {
		t.Fatalf("parse error: %v", rs[6])
	}
}

func TestReadOnlyHidesPropose(t *testing.T) {
	rs := roundTrip(t, server(t, true),
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"propose","arguments":{"title":"x"}}}`,
	)
	for _, tl := range rs[0]["result"].(map[string]any)["tools"].([]any) {
		if tl.(map[string]any)["name"] == "propose" {
			t.Fatal("propose listed in read-only mode")
		}
	}
	if rs[1]["result"].(map[string]any)["isError"] != true {
		t.Fatal("propose should fail in read-only mode")
	}
}

func TestMissingRequiredArgumentIsToolError(t *testing.T) {
	rs := roundTrip(t, server(t, false),
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"feedback","arguments":{"id":"payments/webhooks-arrive-more-than-once"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"nope","arguments":{}}}`,
	)
	if rs[0]["result"].(map[string]any)["isError"] != true || !strings.Contains(text(rs[0]), "helpful is required") {
		t.Fatalf("feedback without helpful: %v", rs[0])
	}
	if rs[1]["result"].(map[string]any)["isError"] != true || !strings.Contains(text(rs[1]), "unknown tool") {
		t.Fatalf("unknown tool: %v", rs[1])
	}
}
