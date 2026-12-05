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

// protocolVersion is the MCP revision this server implements. It is offered
// to clients that do not ask for a revision of their own.
const protocolVersion = "2025-06-18"

// Server answers MCP requests by calling an App. Set the exported fields,
// then call Serve once.
type Server struct {
	App      *app.App
	ReadOnly bool             // hide the propose tool
	Version  string           // reported to clients in serverInfo
	Now      func() time.Time // the clock for dates in new notes; time.Now when nil

	mu  sync.Mutex    // serializes writes to out
	out *json.Encoder // the response stream, set by Serve
}

// request is a JSON-RPC 2.0 request. A request without an ID is a
// notification, which gets no response.
type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// rpcError is a JSON-RPC 2.0 error object, for protocol-level failures such
// as an unknown method. Failures inside a tool are tool results instead.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// response is a JSON-RPC 2.0 response. Exactly one of Result and Error is set.
type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve reads newline-delimited JSON-RPC requests from r and writes a
// response to w for each one that has an ID, until r is exhausted. A line
// that is not valid JSON gets a parse error response and does not stop the
// server. Serve returns the read error, if any; lines over 4 MiB are an error.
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

// send writes one response as a single line. Write errors are dropped: if the
// client has gone, the next read ends Serve anyway.
func (s *Server) send(r response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.out.Encode(r)
}

// handle answers one request and returns either the result to send or a
// protocol error. Errors from tools are returned as results with isError
// set, because MCP reports those to the model rather than to the client.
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

// initializeResult answers initialize. Instructions tell the agent how the
// tools are meant to be used together.
type initializeResult struct {
	ProtocolVersion string       `json:"protocolVersion"`
	Capabilities    capabilities `json:"capabilities"`
	ServerInfo      serverInfo   `json:"serverInfo"`
	Instructions    string       `json:"instructions"`
}

// capabilities declares that this server offers tools and nothing else.
type capabilities struct {
	Tools struct{} `json:"tools"`
}

// serverInfo identifies this server to the client.
type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// toolsListResult answers tools/list.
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

// toolResult answers tools/call. IsError tells the model that the text
// describes a failure it can correct, such as a missing argument.
type toolResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError"`
}

// textContent is a block of plain text in a tool result.
type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// newToolResult wraps text in a single-block tool result.
func newToolResult(text string, isErr bool) toolResult {
	return toolResult{Content: []textContent{{Type: "text", Text: text}}, IsError: isErr}
}

// listTools describes the tools this server offers, in toolset order,
// leaving out those that write notes when the server is read-only.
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

// callTool runs the named tool with its raw JSON arguments and returns the
// text to show the model. An unknown tool, invalid arguments or a refusal in
// read-only mode are errors, which handle reports to the model as a tool
// result rather than as a protocol error.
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
