package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hariya99/team-memory/internal/app"
	"github.com/hariya99/team-memory/internal/store"
)

// handshake opens a session the way a client does, before any other request.
var handshake = []string{
	`{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
	`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
}

// session runs s over pipes, sends each request line in order, and returns
// the responses keyed by their id as JSON text (`1`, `"init"`). Requests are
// sent one at a time, each after the previous response arrives, so that the
// order of effects is the order of the lines; notifications get no response
// and are not waited for. The session ends by closing the client's side,
// which must make Serve return.
func session(t *testing.T, s *Server, reqs ...string) map[string]map[string]any {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- s.Serve(context.Background(), &sdk.IOTransport{Reader: inR, Writer: outW})
		outW.Close()
	}()
	lines := make(chan map[string]any)
	go func() {
		sc := bufio.NewScanner(outR)
		sc.Buffer(nil, 4<<20)
		for sc.Scan() {
			var m map[string]any
			if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
				t.Errorf("bad response %q: %v", sc.Text(), err)
				continue
			}
			lines <- m
		}
		close(lines)
	}()

	resps := map[string]map[string]any{}
	for _, req := range append(append([]string{}, handshake...), reqs...) {
		if _, err := io.WriteString(inW, req+"\n"); err != nil {
			t.Fatal(err)
		}
		var r struct {
			ID json.RawMessage `json:"id"`
		}
		if json.Unmarshal([]byte(req), &r) != nil || r.ID == nil {
			continue
		}
		select {
		case m, ok := <-lines:
			if !ok {
				t.Fatalf("server closed before answering %s", req)
			}
			id, _ := json.Marshal(m["id"])
			resps[string(id)] = m
		case <-time.After(10 * time.Second):
			t.Fatalf("no response to %s", req)
		}
	}
	inW.Close()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return after the client disconnected")
	}
	return resps
}

// server returns a Server over the example knowledge base, with personal
// notes and state in temporary folders.
func server(t *testing.T, readOnly bool) *Server {
	abs, _ := filepath.Abs("../../examples/acme-shop/knowledge")
	cfg := &store.Config{ProjectDir: abs, PersonalDir: t.TempDir(), StateDir: t.TempDir()}
	return &Server{App: &app.App{Cfg: cfg, Warn: func(string) {}}, ReadOnly: readOnly, Version: "test"}
}

// call returns a tools/call request line with the given id, tool and
// arguments (a JSON object).
func call(id int, tool, args string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, tool, args)
}

// result returns the result object of a response, failing if it has none.
func result(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	r, ok := m["result"].(map[string]any)
	if !ok {
		t.Fatalf("expected a result, got %v", m)
	}
	return r
}

// text returns the text of a tool result's first content block.
func text(t *testing.T, m map[string]any) string {
	t.Helper()
	c := result(t, m)["content"].([]any)[0].(map[string]any)
	return c["text"].(string)
}

// isToolError reports whether a response is a tool result with isError set.
func isToolError(t *testing.T, m map[string]any) bool {
	t.Helper()
	return result(t, m)["isError"] == true
}

// protocolError returns the JSON-RPC error code of a response, or 0 if it
// has no error.
func protocolError(m map[string]any) int {
	e, ok := m["error"].(map[string]any)
	if !ok {
		return 0
	}
	return int(e["code"].(float64))
}

// toolNames returns the names in a tools/list response, in order.
func toolNames(t *testing.T, m map[string]any) []string {
	t.Helper()
	var names []string
	for _, tl := range result(t, m)["tools"].([]any) {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	return names
}

func TestProtocol(t *testing.T) {
	rs := session(t, server(t, false),
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		call(3, "search", `{"query":"duplicate webhook events from the payment provider"}`),
		call(4, "read", `{"id":"payments/webhooks-arrive-more-than-once"}`),
		call(5, "read", `{"id":"nope"}`),
		`{"jsonrpc":"2.0","id":6,"method":"bogus"}`,
		`{"jsonrpc":"2.0","id":7,"method":"ping"}`,
	)
	init := result(t, rs[`"init"`])
	if init["protocolVersion"] != "2025-06-18" {
		t.Errorf("initialize should accept the client's version: %v", init)
	}
	if init["serverInfo"].(map[string]any)["name"] != "team-memory" || !strings.Contains(init["instructions"].(string), "Search it") {
		t.Errorf("initialize: %v", init)
	}
	caps := init["capabilities"].(map[string]any)
	if _, ok := caps["tools"]; !ok || len(caps) != 1 {
		t.Errorf("capabilities should be tools only: %v", caps)
	}
	if got := strings.Join(toolNames(t, rs["2"]), ","); got != "feedback,map,propose,read,search" {
		t.Errorf("tools: %s", got)
	}
	if !strings.Contains(text(t, rs["3"]), "1. payments/webhooks-arrive-more-than-once") {
		t.Errorf("search: %s", text(t, rs["3"]))
	}
	if !strings.Contains(text(t, rs["4"]), "processed_webhooks") {
		t.Errorf("read: %s", text(t, rs["4"]))
	}
	if !isToolError(t, rs["5"]) {
		t.Errorf("missing note should be a tool error: %v", rs["5"])
	}
	if protocolError(rs["6"]) != -32601 {
		t.Errorf("unknown method: %v", rs["6"])
	}
	result(t, rs["7"])
}

func TestToolAnnotationsAndSchemas(t *testing.T) {
	rs := session(t, server(t, false), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools := map[string]map[string]any{}
	for _, tl := range result(t, rs["1"])["tools"].([]any) {
		m := tl.(map[string]any)
		tools[m["name"].(string)] = m
	}
	for name, tl := range tools {
		a := tl["annotations"].(map[string]any)
		wantRO := name == "search" || name == "read" || name == "map"
		if a["readOnlyHint"] != wantRO || a["destructiveHint"] != false || a["openWorldHint"] != false {
			t.Errorf("%s annotations: %v", name, a)
		}
	}
	fb := tools["feedback"]["inputSchema"].(map[string]any)
	if req := fmt.Sprint(fb["required"]); req != "[id helpful]" {
		t.Errorf("feedback required = %s", req)
	}
	typ := tools["search"]["inputSchema"].(map[string]any)["properties"].(map[string]any)["type"].(map[string]any)
	if fmt.Sprint(typ["enum"]) != "[business-rule decision gotcha playbook reference]" {
		t.Errorf("search type enum = %v", typ["enum"])
	}
}

func TestReadOnlyLeavesOutPropose(t *testing.T) {
	rs := session(t, server(t, true),
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		call(2, "propose", `{"title":"x"}`),
	)
	for _, name := range toolNames(t, rs["1"]) {
		if name == "propose" {
			t.Fatal("propose listed in read-only mode")
		}
	}
	if protocolError(rs["2"]) != -32602 {
		t.Fatalf("propose should be an unknown tool in read-only mode: %v", rs["2"])
	}
}

func TestArgumentValidation(t *testing.T) {
	rs := session(t, server(t, false),
		call(1, "feedback", `{"id":"payments/webhooks-arrive-more-than-once"}`),
		call(2, "feedback", `{"id":null,"helpful":true}`),
		call(3, "search", `{"query":"   "}`),
		call(4, "search", `{"query":"refunds","type":"nonsense"}`),
		call(5, "read", `{"id":"payments/webhooks-arrive-more-than-once","extra":"ignored"}`),
		call(6, "map", `{}`),
		call(7, "nope", `{}`),
	)
	// Invalid arguments are tool errors, which the model reads and corrects;
	// an unknown tool is a protocol error.
	for _, id := range []string{"1", "2", "4"} {
		if !isToolError(t, rs[id]) || !strings.Contains(text(t, rs[id]), "validating") {
			t.Errorf("call %s should fail validation: %v", id, rs[id])
		}
	}
	if protocolError(rs["7"]) != -32602 {
		t.Errorf("unknown tool: %v", rs["7"])
	}
	if !isToolError(t, rs["3"]) || !strings.Contains(text(t, rs["3"]), "query is required") {
		t.Errorf("blank query: %v", rs["3"])
	}
	if isToolError(t, rs["5"]) || !strings.Contains(text(t, rs["5"]), "processed_webhooks") {
		t.Errorf("an extra argument should be ignored: %v", rs["5"])
	}
	if isToolError(t, rs["6"]) || text(t, rs["6"]) == "" {
		t.Errorf("map: %v", rs["6"])
	}
}

func TestProposeAndFeedbackWrite(t *testing.T) {
	s := server(t, false)
	s.App.Cfg.ProjectDir = t.TempDir()
	s.Now = func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) }
	rs := session(t, s,
		call(1, "propose", `{"scope":"project","title":"Refunds need approval","type":"business-rule","domain":"billing","when":"Changing refunds","lesson":"Ask finance.","why":"Audit.","approved_by":"priya"}`),
		call(2, "search", `{"query":"refunds approval"}`),
	)
	if isToolError(t, rs["1"]) || !strings.Contains(text(t, rs["1"]), "billing/refunds-need-approval") {
		t.Fatalf("propose: %v", rs["1"])
	}
	if !strings.Contains(text(t, rs["2"]), "billing/refunds-need-approval") {
		t.Fatalf("the proposed note should be searchable: %s", text(t, rs["2"]))
	}
}

// TestMalformedInputEndsSession checks that a line that is not JSON ends
// the session promptly, as the SDK's transport does, instead of hanging.
func TestMalformedInputEndsSession(t *testing.T) {
	inR, inW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- server(t, false).Serve(context.Background(), &sdk.IOTransport{Reader: inR, Writer: nopWriteCloser{io.Discard}})
	}()
	go io.WriteString(inW, "not json\n")
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return after malformed input")
	}
	inW.Close()
}

// nopWriteCloser adds a Close that does nothing to an io.Writer.
type nopWriteCloser struct{ io.Writer }

// Close does nothing and returns nil.
func (nopWriteCloser) Close() error { return nil }
