// Package mcp serves team-memory's tools to agents over the Model Context
// Protocol. The protocol itself (JSON-RPC framing, version negotiation,
// argument validation) comes from the official Go SDK; this package declares
// the tools and connects them to an app.App.
package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hariya99/team-memory/internal/app"
)

// instructions tell the agent how the tools are meant to be used together.
// Clients show them to the model when the session starts.
const instructions = "Team memory holds lessons approved by this project's contributors. " +
	"Search it with a description of your task before starting work, read matching notes, and follow them. " +
	"Only call propose after the user has explicitly approved the exact lesson text."

// Server answers MCP requests by calling an App. Set the exported fields,
// then call Serve.
type Server struct {
	App      *app.App
	ReadOnly bool             // leave out the tools that write notes
	Version  string           // reported to clients in serverInfo
	Now      func() time.Time // the clock for dates in new notes; time.Now when nil
}

// Serve runs one MCP session over t until the client disconnects or ctx is
// cancelled. In production t is an sdk.StdioTransport; tests use an
// sdk.IOTransport over pipes. The server advertises only the tools
// capability: tools, and no logging, prompts or resources.
func (s *Server) Serve(ctx context.Context, t sdk.Transport) error {
	return s.newSDKServer().Run(ctx, t)
}

// newSDKServer builds the SDK server with every tool in toolset, leaving out
// those that write notes when the server is read-only. A tool left out is
// unknown to the client, so it can neither be listed nor called.
func (s *Server) newSDKServer() *sdk.Server {
	if s.Now == nil {
		s.Now = time.Now
	}
	srv := sdk.NewServer(
		&sdk.Implementation{Name: "team-memory", Version: s.Version},
		&sdk.ServerOptions{Instructions: instructions, Capabilities: &sdk.ServerCapabilities{}},
	)
	for _, t := range toolset {
		if t.writesNotes && s.ReadOnly {
			continue
		}
		t.register(s, srv, &sdk.Tool{
			Name:        t.name,
			Description: t.description,
			Annotations: annotations(t),
		})
	}
	return srv
}

// annotations returns the hints clients see for t. Every tool works only on
// the knowledge folders and the local usage log, so none is open-world, and
// none deletes or overwrites data: propose adds a note and at most marks an
// older one as superseded.
func annotations(t tool) *sdk.ToolAnnotations {
	no := false
	return &sdk.ToolAnnotations{ReadOnlyHint: t.readOnly, DestructiveHint: &no, OpenWorldHint: &no}
}
