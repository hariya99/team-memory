package mcp

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/hariya99/team-memory/internal/app"
	"github.com/hariya99/team-memory/internal/search"
)

// A tool is one entry of tools/list and the code that answers tools/call.
//
// To add a tool, write an argument struct (see schema.go for its tags), a
// Server method that takes it, and an entry in toolset. The schema is
// generated from the struct, so there is nothing else to keep in step.
type tool struct {
	name        string
	description string
	readOnly    bool // advertised as readOnlyHint
	writesNotes bool // hidden, and refused, when the server is read-only
	handler     handler
}

// handler is what a tool needs from its implementation: the schema of its
// arguments, and a way to decode those arguments and run.
type handler interface {
	schema() *objectSchema
	call(s *Server, raw json.RawMessage) (string, error)
}

// typed adapts a Server method that takes an argument struct A to the
// handler interface, so that tool methods deal only in typed values and never
// in raw JSON.
type typed[A any] func(*Server, A) (string, error)

// handle returns the handler for a tool method, given as a method expression
// such as (*Server).search. It exists so the type parameter is inferred.
func handle[A any](f func(*Server, A) (string, error)) handler { return typed[A](f) }

// schema derives the input schema from A.
func (f typed[A]) schema() *objectSchema { return schemaFor(reflect.TypeFor[A]()) }

// call decodes raw into an A, checking required arguments, and runs the method.
func (f typed[A]) call(s *Server, raw json.RawMessage) (string, error) {
	var args A
	if err := decodeArgs(raw, f.schema(), &args); err != nil {
		return "", err
	}
	return f(s, args)
}

// toolset lists every tool, in the order tools/list returns them. The
// descriptions are written for the model: they say when to call each tool,
// not only what it does.
var toolset = []tool{
	{
		name:        "search",
		description: "Find lessons that apply to a task. Pass a plain description of what you are about to do (not just keywords). Returns ranked note IDs with their summaries; call read for the full note.",
		readOnly:    true,
		handler:     handle((*Server).search),
	},
	{
		name:        "read",
		description: "Read a lesson in full by its ID (e.g. billing/refund-approval, or org:billing/refund-approval for a specific scope).",
		readOnly:    true,
		handler:     handle((*Server).read),
	},
	{
		name:        "map",
		description: "List every current lesson, grouped by scope and domain, with one line each.",
		readOnly:    true,
		handler:     handle((*Server).mapNotes),
	},
	{
		name:        "feedback",
		description: "Record whether a lesson helped with the task. Call it after using a lesson; it guides which lessons the team keeps.",
		handler:     handle((*Server).feedback),
	},
	{
		name: "propose",
		description: "Write a lesson to disk. ONLY call this after the user has seen and explicitly approved the exact text. " +
			"scope=personal (default) stays on this machine; scope=project writes to the repo's knowledge folder for a pull request and requires approved_by. Never include secrets or personal data.",
		writesNotes: true,
		handler:     handle((*Server).propose),
	},
}

// findTool returns the tool called name, reporting whether there is one.
func findTool(name string) (tool, bool) {
	for _, t := range toolset {
		if t.name == name {
			return t, true
		}
	}
	return tool{}, false
}

// searchArgs are the arguments of the search tool.
type searchArgs struct {
	Query          string `json:"query" required:"true" desc:"What you are working on, in a sentence"`
	Limit          int    `json:"limit" desc:"Maximum results (default 5)"`
	Domain         string `json:"domain" desc:"Only this domain, e.g. billing"`
	Type           string `json:"type" enum:"noteType"`
	IncludeHistory bool   `json:"include_history" desc:"Include superseded lessons"`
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
	ID string `json:"id" required:"true" desc:"Note ID from search or map"`
}

// read returns one lesson in full; see app.App.Read for how IDs resolve.
func (s *Server) read(a readArgs) (string, error) { return s.App.Read(a.ID) }

// mapNotes lists every current lesson. It takes no arguments, and is not
// called map because that is a Go keyword.
func (s *Server) mapNotes(struct{}) (string, error) { return s.App.Map(false), nil }

// feedbackArgs are the arguments of the feedback tool. Helpful is required
// so that a missing rating is never recorded as "not helpful".
type feedbackArgs struct {
	ID      string `json:"id" required:"true" desc:"Note ID"`
	Helpful bool   `json:"helpful" required:"true"`
	Comment string `json:"comment" desc:"Optional: what was missing or wrong"`
}

// feedback records whether a lesson helped with the task at hand.
func (s *Server) feedback(a feedbackArgs) (string, error) {
	return s.App.Feedback(a.ID, a.Helpful, a.Comment), nil
}

// proposeArgs are the arguments of the propose tool. They mirror
// app.Proposal field for field, so one converts directly to the other and the
// compiler reports any mismatch.
type proposeArgs struct {
	Scope        string   `json:"scope" enum:"proposeScope"`
	Title        string   `json:"title" required:"true" desc:"Short, specific title stating the lesson"`
	Type         string   `json:"type" required:"true" enum:"noteType"`
	Domain       string   `json:"domain" desc:"Area of the system or business, e.g. billing"`
	Tags         []string `json:"tags" desc:"A few search keywords"`
	When         string   `json:"when" required:"true" desc:"One sentence: the situation in which this lesson applies"`
	Lesson       string   `json:"lesson" required:"true" desc:"What to do (or avoid), concretely"`
	Why          string   `json:"why" required:"true" desc:"The reason, especially business or historical context the code does not show"`
	Example      string   `json:"example" desc:"Optional concrete example: command, snippet or case"`
	Evidence     []string `json:"evidence" desc:"Links to PRs, incidents, tickets or docs"`
	Owner        string   `json:"owner" desc:"GitHub handle of the person who answers questions about it"`
	Author       string   `json:"author" desc:"GitHub handle of who recorded it"`
	ApprovedBy   string   `json:"approved_by" desc:"GitHub handle of the person who approved it (required for project scope)"`
	Supersedes   string   `json:"supersedes" desc:"ID of an older note in the same scope that this replaces"`
	ReviewMonths int      `json:"review_months" desc:"Months until it should be re-checked (default 6)"`
}

// propose writes a lesson the user has approved; see app.App.Propose for
// the rules it enforces. It is only offered when the server is not read-only.
func (s *Server) propose(a proposeArgs) (string, error) {
	return s.App.Propose(app.Proposal(a), s.Now())
}
