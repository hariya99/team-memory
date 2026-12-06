package mcp

import (
	"context"
	"errors"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hariya99/team-memory/internal/app"
	"github.com/hariya99/team-memory/internal/search"
)

// A tool is one entry of tools/list and the code that answers tools/call.
//
// To add a tool, write an argument struct (see schema.go for its tags), a
// Server method that takes it, and an entry in toolset. The schema is
// inferred from the struct, so there is nothing else to keep in step.
type tool struct {
	name        string
	description string
	readOnly    bool // advertised as readOnlyHint
	writesNotes bool // left out when the server is read-only
	register    registrar
}

// registrar adds a tool, described by t, to srv, answering calls with a
// method of s.
type registrar func(s *Server, srv *sdk.Server, t *sdk.Tool)

// handle returns the registrar for a tool method, given as a method
// expression such as (*Server).search, so that tool methods deal only in
// typed arguments and text. The SDK decodes and validates the arguments
// against inputSchema before the method runs; the method's text becomes the
// result, and its error a tool error the model can read and correct.
func handle[A any](f func(*Server, A) (string, error)) registrar {
	return func(s *Server, srv *sdk.Server, t *sdk.Tool) {
		t.InputSchema = inputSchema[A]()
		sdk.AddTool(srv, t, func(_ context.Context, _ *sdk.CallToolRequest, a A) (*sdk.CallToolResult, any, error) {
			text, err := f(s, a)
			if err != nil {
				return nil, nil, err
			}
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: text}}}, nil, nil
		})
	}
}

// toolset lists every tool, in the order tools/list returns them. The
// descriptions are written for the model: they say when to call each tool,
// not only what it does.
var toolset = []tool{
	{
		name:        "search",
		description: "Find lessons that apply to a task. Pass a plain description of what you are about to do (not just keywords). Returns ranked note IDs with their summaries; call read for the full note.",
		readOnly:    true,
		register:    handle((*Server).search),
	},
	{
		name:        "read",
		description: "Read a lesson in full by its ID (e.g. billing/refund-approval, or org:billing/refund-approval for a specific scope).",
		readOnly:    true,
		register:    handle((*Server).read),
	},
	{
		name:        "map",
		description: "List every current lesson, grouped by scope and domain, with one line each.",
		readOnly:    true,
		register:    handle((*Server).mapNotes),
	},
	{
		name:        "feedback",
		description: "Record whether a lesson helped with the task. Call it after using a lesson; it guides which lessons the team keeps.",
		register:    handle((*Server).feedback),
	},
	{
		name: "propose",
		description: "Write a lesson to disk. ONLY call this after the user has seen and explicitly approved the exact text. " +
			"scope=personal (default) stays on this machine; scope=project writes to the repo's knowledge folder for a pull request and requires approved_by. Never include secrets or personal data.",
		writesNotes: true,
		register:    handle((*Server).propose),
	},
}

// searchArgs are the arguments of the search tool.
type searchArgs struct {
	Query          string `json:"query" jsonschema:"What you are working on, in a sentence"`
	Limit          int    `json:"limit,omitempty" jsonschema:"Maximum results (default 5)"`
	Domain         string `json:"domain,omitempty" jsonschema:"Only this domain, e.g. billing"`
	Type           string `json:"type,omitempty" enum:"noteType"`
	IncludeHistory bool   `json:"include_history,omitempty" jsonschema:"Include superseded lessons"`
}

// search finds lessons that apply to the task described in the query. A
// whitespace-only query is refused, since it would match nothing useful.
func (s *Server) search(a searchArgs) (string, error) {
	if strings.TrimSpace(a.Query) == "" {
		return "", errors.New("query is required")
	}
	res := s.App.Search(search.Options{Query: a.Query, Limit: a.Limit, Domain: a.Domain, Type: a.Type, IncludeHistory: a.IncludeHistory})
	return app.FormatResults(a.Query, res), nil
}

// readArgs are the arguments of the read tool.
type readArgs struct {
	ID string `json:"id" jsonschema:"Note ID from search or map"`
}

// read returns one lesson in full; see app.App.Read for how IDs resolve.
func (s *Server) read(a readArgs) (string, error) { return s.App.Read(a.ID) }

// mapNotes lists every current lesson. It takes no arguments, and is not
// called map because that is a Go keyword.
func (s *Server) mapNotes(struct{}) (string, error) { return s.App.Map(false), nil }

// feedbackArgs are the arguments of the feedback tool. Helpful has no
// omitempty, which makes it required, so that a missing rating is never
// recorded as "not helpful".
type feedbackArgs struct {
	ID      string `json:"id" jsonschema:"Note ID"`
	Helpful bool   `json:"helpful"`
	Comment string `json:"comment,omitempty" jsonschema:"Optional: what was missing or wrong"`
}

// feedback records whether a lesson helped with the task at hand.
func (s *Server) feedback(a feedbackArgs) (string, error) {
	return s.App.Feedback(a.ID, a.Helpful, a.Comment), nil
}

// proposeArgs are the arguments of the propose tool. They mirror
// app.Proposal field for field, so one converts directly to the other and the
// compiler reports any mismatch.
type proposeArgs struct {
	Scope        string   `json:"scope,omitempty" enum:"proposeScope"`
	Title        string   `json:"title" jsonschema:"Short, specific title stating the lesson"`
	Type         string   `json:"type" enum:"noteType"`
	Domain       string   `json:"domain,omitempty" jsonschema:"Area of the system or business, e.g. billing"`
	Tags         []string `json:"tags,omitempty" jsonschema:"A few search keywords"`
	When         string   `json:"when" jsonschema:"One sentence: the situation in which this lesson applies"`
	Lesson       string   `json:"lesson" jsonschema:"What to do (or avoid), concretely"`
	Why          string   `json:"why" jsonschema:"The reason, especially business or historical context the code does not show"`
	Example      string   `json:"example,omitempty" jsonschema:"Optional concrete example: command, snippet or case"`
	Evidence     []string `json:"evidence,omitempty" jsonschema:"Links to PRs, incidents, tickets or docs"`
	Owner        string   `json:"owner,omitempty" jsonschema:"GitHub handle of the person who answers questions about it"`
	Author       string   `json:"author,omitempty" jsonschema:"GitHub handle of who recorded it"`
	ApprovedBy   string   `json:"approved_by,omitempty" jsonschema:"GitHub handle of the person who approved it (required for project scope)"`
	Supersedes   string   `json:"supersedes,omitempty" jsonschema:"ID of an older note in the same scope that this replaces"`
	ReviewMonths int      `json:"review_months,omitempty" jsonschema:"Months until it should be re-checked (default 6)"`
}

// propose writes a lesson the user has approved; see app.App.Propose for
// the rules it enforces. It is only offered when the server is not read-only.
func (s *Server) propose(a proposeArgs) (string, error) {
	return s.App.Propose(app.Proposal(a), s.Now())
}
