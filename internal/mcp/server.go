// Package mcp is a minimal Model Context Protocol server over stdio
// (newline-delimited JSON-RPC 2.0), written against the standard library only.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/hariya99/team-memory/internal/app"
	"github.com/hariya99/team-memory/internal/search"
)

const protocolVersion = "2025-06-18"

// Server answers MCP requests using an App.
type Server struct {
	App      *app.App
	ReadOnly bool // hide the propose tool
	Version  string
	Now      func() time.Time

	mu  sync.Mutex
	out *json.Encoder
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve reads requests from r and writes responses to w until r closes.
func (s *Server) Serve(r io.Reader, w io.Writer) error {
	if s.Now == nil {
		s.Now = time.Now
	}
	s.out = json.NewEncoder(w)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4*1024*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.send(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			continue // notification: nothing to answer
		}
		result, rerr := s.handle(req)
		resp := response{JSONRPC: "2.0", ID: req.ID}
		if rerr != nil {
			resp.Error = rerr
		} else {
			resp.Result = result
		}
		s.send(resp)
	}
	return sc.Err()
}

func (s *Server) send(r response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.out.Encode(r)
}

func (s *Server) handle(req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		v := p.ProtocolVersion
		if v == "" {
			v = protocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "team-memory", "version": s.Version},
			"instructions": "Team memory holds lessons approved by this project's contributors. " +
				"Search it with a description of your task before starting work, read matching notes, and follow them. " +
				"Only call propose after the user has explicitly approved the exact lesson text.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.tools()}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		text, err := s.call(p.Name, p.Arguments)
		if err != nil {
			return toolResult(err.Error(), true), nil
		}
		return toolResult(text, false), nil
	default:
		return nil, &rpcError{-32601, "method not found: " + req.Method}
	}
}

func toolResult(text string, isErr bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isErr,
	}
}

func (s *Server) call(name string, raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	switch name {
	case "search":
		var a struct {
			Query          string `json:"query"`
			Limit          int    `json:"limit"`
			Domain         string `json:"domain"`
			Type           string `json:"type"`
			IncludeHistory bool   `json:"include_history"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", err
		}
		if strings.TrimSpace(a.Query) == "" {
			return "", fmt.Errorf("query is required")
		}
		res := s.App.Search(search.Options{Query: a.Query, Limit: a.Limit, Domain: a.Domain, Type: a.Type, IncludeHistory: a.IncludeHistory})
		return app.FormatResults(a.Query, res), nil
	case "read":
		var a struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", err
		}
		return s.App.Read(a.ID)
	case "map":
		return s.App.Map(false), nil
	case "feedback":
		var a struct {
			ID      string `json:"id"`
			Helpful bool   `json:"helpful"`
			Comment string `json:"comment"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", err
		}
		if a.ID == "" {
			return "", fmt.Errorf("id is required")
		}
		return s.App.Feedback(a.ID, a.Helpful, a.Comment), nil
	case "propose":
		if s.ReadOnly {
			return "", fmt.Errorf("this server is read-only")
		}
		var a struct {
			Scope        string   `json:"scope"`
			Title        string   `json:"title"`
			Type         string   `json:"type"`
			Domain       string   `json:"domain"`
			Tags         []string `json:"tags"`
			When         string   `json:"when"`
			Lesson       string   `json:"lesson"`
			Why          string   `json:"why"`
			Example      string   `json:"example"`
			Evidence     []string `json:"evidence"`
			Owner        string   `json:"owner"`
			Author       string   `json:"author"`
			ApprovedBy   string   `json:"approved_by"`
			Supersedes   string   `json:"supersedes"`
			ReviewMonths int      `json:"review_months"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", err
		}
		return s.App.Propose(app.Proposal(a), s.Now())
	}
	return "", fmt.Errorf("unknown tool %q", name)
}

func (s *Server) tools() []map[string]any {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	list := func(desc string) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
	}
	ro := map[string]any{"readOnlyHint": true, "openWorldHint": false}
	tools := []map[string]any{
		{
			"name":        "search",
			"description": "Find lessons that apply to a task. Pass a plain description of what you are about to do (not just keywords). Returns ranked note IDs with their summaries; call read for the full note.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":           str("What you are working on, in a sentence"),
					"limit":           map[string]any{"type": "integer", "description": "Maximum results (default 5)"},
					"domain":          str("Only this domain, e.g. billing"),
					"type":            map[string]any{"type": "string", "enum": []string{"business-rule", "decision", "gotcha", "playbook", "reference"}},
					"include_history": map[string]any{"type": "boolean", "description": "Include superseded lessons"},
				},
				"required": []string{"query"},
			},
			"annotations": ro,
		},
		{
			"name":        "read",
			"description": "Read a lesson in full by its ID (e.g. billing/refund-approval, or org:billing/refund-approval for a specific scope).",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"id": str("Note ID from search or map")},
				"required":   []string{"id"},
			},
			"annotations": ro,
		},
		{
			"name":        "map",
			"description": "List every current lesson, grouped by scope and domain, with one line each.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			"annotations": ro,
		},
		{
			"name":        "feedback",
			"description": "Record whether a lesson helped with the task. Call it after using a lesson; it guides which lessons the team keeps.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":      str("Note ID"),
					"helpful": map[string]any{"type": "boolean"},
					"comment": str("Optional: what was missing or wrong"),
				},
				"required": []string{"id", "helpful"},
			},
		},
	}
	if !s.ReadOnly {
		tools = append(tools, map[string]any{
			"name": "propose",
			"description": "Write a lesson to disk. ONLY call this after the user has seen and explicitly approved the exact text. " +
				"scope=personal (default) stays on this machine; scope=project writes to the repo's knowledge folder for a pull request and requires approved_by. Never include secrets or personal data.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope":         map[string]any{"type": "string", "enum": []string{"personal", "project"}},
					"title":         str("Short, specific title stating the lesson"),
					"type":          map[string]any{"type": "string", "enum": []string{"business-rule", "decision", "gotcha", "playbook", "reference"}},
					"domain":        str("Area of the system or business, e.g. billing"),
					"tags":          list("A few search keywords"),
					"when":          str("One sentence: the situation in which this lesson applies"),
					"lesson":        str("What to do (or avoid), concretely"),
					"why":           str("The reason, especially business or historical context the code does not show"),
					"example":       str("Optional concrete example: command, snippet or case"),
					"evidence":      list("Links to PRs, incidents, tickets or docs"),
					"owner":         str("GitHub handle of the person who answers questions about it"),
					"author":        str("GitHub handle of who recorded it"),
					"approved_by":   str("GitHub handle of the person who approved it (required for project scope)"),
					"supersedes":    str("ID of an older note in the same scope that this replaces"),
					"review_months": map[string]any{"type": "integer", "description": "Months until it should be re-checked (default 6)"},
				},
				"required": []string{"title", "type", "when", "lesson", "why"},
			},
			"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": false, "openWorldHint": false},
		})
	}
	return tools
}
