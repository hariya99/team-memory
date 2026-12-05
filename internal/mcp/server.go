// Package mcp is a minimal Model Context Protocol server over stdio
// (newline-delimited JSON-RPC 2.0), written against the standard library only.
package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/hariya99/team-memory/internal/app"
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
		return initializeResult{
			ProtocolVersion: v,
			Capabilities:    capabilities{Tools: struct{}{}},
			ServerInfo:      serverInfo{Name: "team-memory", Version: s.Version},
			Instructions: "Team memory holds lessons approved by this project's contributors. " +
				"Search it with a description of your task before starting work, read matching notes, and follow them. " +
				"Only call propose after the user has explicitly approved the exact lesson text.",
		}, nil
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		return toolsListResult{Tools: s.listTools()}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		text, err := s.callTool(p.Name, p.Arguments)
		if err != nil {
			return newToolResult(err.Error(), true), nil
		}
		return newToolResult(text, false), nil
	default:
		return nil, &rpcError{-32601, "method not found: " + req.Method}
	}
}

type initializeResult struct {
	ProtocolVersion string       `json:"protocolVersion"`
	Capabilities    capabilities `json:"capabilities"`
	ServerInfo      serverInfo   `json:"serverInfo"`
	Instructions    string       `json:"instructions"`
}

type capabilities struct {
	Tools struct{} `json:"tools"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type toolsListResult struct {
	Tools []toolInfo `json:"tools"`
}

// toolInfo is how tools/list describes a tool.
type toolInfo struct {
	Name        string        `json:"name"`
	Description string        `json:"description"`
	InputSchema *objectSchema `json:"inputSchema"`
	Annotations annotations   `json:"annotations"`
}

// annotations are hints to the client. None of the tools reach outside
// the knowledge folders or destroy data.
type annotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

type toolResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func newToolResult(text string, isErr bool) toolResult {
	return toolResult{Content: []textContent{{Type: "text", Text: text}}, IsError: isErr}
}

// listTools describes the tools this server offers.
func (s *Server) listTools() []toolInfo {
	var out []toolInfo
	for _, t := range toolset {
		if t.writesNotes && s.ReadOnly {
			continue
		}
		out = append(out, toolInfo{
			Name:        t.name,
			Description: t.description,
			InputSchema: t.handler.schema(),
			Annotations: annotations{ReadOnlyHint: t.readOnly},
		})
	}
	return out
}

// callTool runs the named tool. Its error is reported to the model as a
// tool result, not as a protocol error.
func (s *Server) callTool(name string, raw json.RawMessage) (string, error) {
	t, ok := findTool(name)
	if !ok {
		return "", fmt.Errorf("unknown tool %q", name)
	}
	if t.writesNotes && s.ReadOnly {
		return "", errors.New("this server is read-only")
	}
	return t.handler.call(s, raw)
}
