// Package app holds the operations shared by the CLI and the MCP server.
package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/hariya99/team-memory/internal/embed"
	"github.com/hariya99/team-memory/internal/lint"
	"github.com/hariya99/team-memory/internal/note"
	"github.com/hariya99/team-memory/internal/search"
	"github.com/hariya99/team-memory/internal/store"
	"github.com/hariya99/team-memory/internal/usage"
)

// App carries what every operation needs: where each scope's notes live,
// the optional embeddings client and the usage log. Notes are re-read from
// disk on each call, so an App never serves stale lessons.
type App struct {
	Cfg   *store.Config
	Emb   *embed.Client // nil when semantic search is not configured
	Usage *usage.Log    // nil disables usage tracking
	Warn  func(string)  // receives problems that should not stop the operation
}

// New returns an App for the repository containing dir. Folder locations come
// from store.Resolve, and the embeddings client from the TM_EMBED_* variables.
// Warnings go to stderr, so they never mix with MCP traffic on stdout.
func New(dir string) (*App, error) {
	cfg, err := store.Resolve(dir)
	if err != nil {
		return nil, err
	}
	return &App{
		Cfg:   cfg,
		Emb:   embed.FromEnv(cfg.StateDir),
		Usage: usage.Open(cfg.StateDir),
		Warn:  func(s string) { fmt.Fprintln(os.Stderr, "team-memory:", s) },
	}, nil
}

// notes loads every scope, reporting unreadable or malformed files through
// Warn so that one bad note does not hide the rest.
func (a *App) notes() []*note.Note {
	ns, errs := a.Cfg.LoadAll()
	for _, e := range errs {
		a.Warn(e.Error())
	}
	return ns
}

// MaxMapEntries caps the map shown at session start, so a large knowledge
// base does not crowd out the agent's context. Search still finds the rest.
const MaxMapEntries = 120

// Map lists every visible, non-superseded, non-draft note, grouped by scope
// (narrowest first) and then by domain, one line per note. With brief set,
// it prepends the instructions an agent needs at session start. The output
// is plain Markdown, for both agents and terminals.
func (a *App) Map(brief bool) string {
	notes := search.Visible(a.notes())
	var live []*note.Note
	for _, n := range notes {
		if n.Status != "superseded" && n.Status != "draft" {
			live = append(live, n)
		}
	}
	var b strings.Builder
	if brief {
		b.WriteString("# Team memory\n")
		b.WriteString("Lessons recorded and approved by this project's contributors. Before starting a task, " +
			"call the team-memory `search` tool with a description of the task and read the notes that match. " +
			"Follow active notes; treat [disputed] ones as open questions. At the end of a session, offer to run /lesson.\n\n")
	}
	if len(live) == 0 {
		b.WriteString("(No lessons recorded yet. Use /lesson at the end of a session to add the first one.)\n")
		return b.String()
	}
	sort.SliceStable(live, func(i, j int) bool {
		si, sj := scopeOrder(live[i].Scope), scopeOrder(live[j].Scope)
		if si != sj {
			return si < sj
		}
		return live[i].ID < live[j].ID
	})
	scope, domain := "", "\x00"
	shown := 0
	for _, n := range live {
		if shown == MaxMapEntries {
			fmt.Fprintf(&b, "\n…and %d more. Use search to find them.\n", len(live)-shown)
			break
		}
		if n.Scope != scope {
			scope, domain = n.Scope, "\x00"
			fmt.Fprintf(&b, "\n## %s\n", scopeLabel(scope))
		}
		if n.Domain != domain {
			domain = n.Domain
			d := domain
			if d == "" {
				d = "general"
			}
			fmt.Fprintf(&b, "%s:\n", d)
		}
		flag := ""
		if n.Status == "disputed" {
			flag = " [disputed]"
		}
		fmt.Fprintf(&b, "- %s (%s)%s: %s\n", n.ID, n.Type, flag, n.Summary())
		shown++
	}
	return b.String()
}

// scopeOrder sorts scopes narrowest first, the order in which they override
// one another.
func scopeOrder(s string) int {
	switch s {
	case "personal":
		return 0
	case "project":
		return 1
	}
	return 2
}

// scopeLabel is the heading Map shows for a scope.
func scopeLabel(s string) string {
	switch s {
	case "personal":
		return "Personal (only you)"
	case "org":
		return "Organization"
	}
	return "Project"
}

// Search ranks notes for opts (see search.Run) and records each returned note
// as a "hit" in the usage log, so stats can show which lessons surface.
func (a *App) Search(opts search.Options) []search.Result {
	res := search.Run(a.notes(), opts, a.Emb, a.Warn)
	var ev []usage.Event
	for _, r := range res {
		ev = append(ev, usage.Event{Kind: "hit", NoteID: r.Note.Scope + ":" + r.Note.ID, Query: opts.Query})
	}
	a.Usage.Add(ev...)
	return res
}

// FormatResults renders search results as text for an agent or a terminal.
// Each result shows who owns and approved the note and why it matched, so the
// reader can judge how far to trust it. An empty result says so explicitly,
// which tells an agent to carry on rather than keep searching.
func FormatResults(q string, res []search.Result) string {
	if len(res) == 0 {
		return fmt.Sprintf("No lessons match %q. Proceed normally, and consider recording what you learn with /lesson.", q)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d lesson(s) for %q. Read the ones that apply before acting.\n", len(res), q)
	for i, r := range res {
		n := r.Note
		fmt.Fprintf(&b, "\n%d. %s  [%s · %s · %s]\n", i+1, n.ID, n.Scope, n.Type, n.Status)
		fmt.Fprintf(&b, "   %s\n", n.Title)
		if n.When != "" {
			fmt.Fprintf(&b, "   when: %s\n", n.When)
		}
		meta := "   owner: " + dash(n.Owner) + " · approved by: " + dash(n.ApprovedBy) + " · review by: " + dash(n.ReviewBy)
		b.WriteString(meta + "\n")
		fmt.Fprintf(&b, "   matched by: %s\n", strings.Join(r.MatchedBy, " + "))
		if len(r.Shadows) > 0 {
			fmt.Fprintf(&b, "   overrides: %s\n", strings.Join(r.Shadows, ", "))
		}
	}
	return b.String()
}

// dash shows an empty field as an em dash, so a missing value is visible.
func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// Read returns a note's full text, headed by its scope and path, and records
// the read in the usage log. id may be prefixed with a scope, as in
// "org:billing/refund-approval"; otherwise the narrowest match wins. A leading
// slash and a trailing ".md" are tolerated. A superseded note is still
// returned, but with a pointer to the note that replaces it.
func (a *App) Read(id string) (string, error) {
	scope := ""
	if s, rest, ok := strings.Cut(id, ":"); ok && note.Contains(note.Scopes, s) {
		scope, id = s, rest
	}
	id = strings.TrimSuffix(strings.TrimPrefix(id, "/"), ".md")
	for _, n := range a.notes() {
		if n.ID != id || (scope != "" && n.Scope != scope) {
			continue
		}
		data, err := os.ReadFile(n.Path)
		if err != nil {
			return "", err
		}
		a.Usage.Add(usage.Event{Kind: "read", NoteID: n.Scope + ":" + n.ID})
		out := fmt.Sprintf("[%s scope · %s]\n\n%s", n.Scope, n.Path, data)
		if n.Status == "superseded" {
			out = fmt.Sprintf("NOTE: this lesson was superseded by %s. Read that one instead unless you need history.\n\n", n.SupersededBy) + out
		}
		return out, nil
	}
	return "", fmt.Errorf("no note with ID %q (IDs look like domain/slug; use search or map to find them)", id)
}

// Proposal is a lesson to write after a human has approved it. Its fields map
// onto a note's front matter and body; see Propose for which are required.
type Proposal struct {
	Scope        string // personal (default) or project
	Title        string
	Type         string
	Domain       string
	Tags         []string
	When         string   // the situation in which the lesson applies
	Lesson       string   // what to do
	Why          string   // the reason, especially business context
	Example      string   // optional concrete example
	Evidence     []string // links to PRs, incidents or docs
	Owner        string   // handle of whoever answers questions; defaults to ApprovedBy, then Author
	Author       string
	ApprovedBy   string // required for project scope
	Supersedes   string // ID of a note in the same scope that this replaces
	ReviewMonths int    // months until review; 6 when zero
}

// handleRe matches a GitHub user name, with or without the leading "@".
var handleRe = regexp.MustCompile(`^@?[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Propose validates an approved lesson and writes it as a new note, returning
// a message that tells the agent what happened and what to do next.
//
// Title, Type, When, Lesson and Why are required, as is ApprovedBy for the
// project scope. A personal note without an approver is saved as a draft.
// Propose refuses to write text that looks like it contains a secret, and it
// never overwrites an existing note. With Supersedes set, the old note is kept
// for history and marked as superseded by the new one.
//
// Propose only writes files: it never commits or pushes, because sharing a
// lesson must go through a normal, human-reviewed pull request.
func (a *App) Propose(p Proposal, now time.Time) (string, error) {
	if p.Scope == "" {
		p.Scope = "personal"
	}
	if p.Scope != "personal" && p.Scope != "project" {
		return "", errors.New("scope must be personal or project (org notes go through the org knowledge repo)")
	}
	if strings.TrimSpace(p.Title) == "" || strings.TrimSpace(p.When) == "" || strings.TrimSpace(p.Lesson) == "" {
		return "", errors.New("title, when and lesson are required")
	}
	if !note.Contains(note.Types, p.Type) {
		return "", fmt.Errorf("type must be one of %s", strings.Join(note.Types, ", "))
	}
	if strings.TrimSpace(p.Why) == "" {
		return "", errors.New("why is required: a lesson without its reason gets misapplied")
	}
	if p.Scope == "project" && strings.TrimSpace(p.ApprovedBy) == "" {
		return "", errors.New("approved_by is required for project notes: ask the user who approved this lesson")
	}
	for _, h := range []string{p.Owner, p.ApprovedBy, p.Author} {
		if h != "" && !handleRe.MatchString(h) {
			return "", fmt.Errorf("%q is not a valid handle; use a GitHub username like @alice", h)
		}
	}
	if p.Owner == "" {
		p.Owner = p.ApprovedBy
	}
	if p.Owner == "" {
		p.Owner = p.Author
	}
	if p.Owner == "" {
		return "", errors.New("owner is required: who answers questions about this lesson?")
	}
	if p.ReviewMonths <= 0 {
		p.ReviewMonths = 6
	}

	var body strings.Builder
	fmt.Fprintf(&body, "## Lesson\n\n%s\n\n## Why\n\n%s\n", strings.TrimSpace(p.Lesson), strings.TrimSpace(p.Why))
	if strings.TrimSpace(p.Example) != "" {
		fmt.Fprintf(&body, "\n## Example\n\n%s\n", strings.TrimSpace(p.Example))
	}
	status := "active"
	if p.Scope == "personal" && p.ApprovedBy == "" {
		status = "draft"
	}
	n := &note.Note{
		Title: p.Title, Type: p.Type, Status: status, Domain: note.Slugify(p.Domain), Tags: p.Tags,
		When: p.When, Owner: at(p.Owner), Author: at(p.Author), ApprovedBy: at(p.ApprovedBy),
		Created: now.Format("2006-01-02"), ReviewBy: now.AddDate(0, p.ReviewMonths, 0).Format("2006-01-02"),
		Evidence: p.Evidence, Body: body.String(),
	}
	text := note.Render(n)
	if found := lint.Secrets(text); len(found) > 0 {
		return "", fmt.Errorf("refusing to write: the lesson appears to contain a %s. Remove it and describe where the secret lives instead", strings.Join(found, ", "))
	}

	root := a.Cfg.Dir(p.Scope)
	slug := note.Slugify(p.Title)
	if slug == "" {
		return "", errors.New("title must contain letters or digits")
	}
	id := slug
	if n.Domain != "" {
		id = n.Domain + "/" + slug
	}
	path := filepath.Join(root, filepath.FromSlash(id)+".md")
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("%s already exists; pick a different title or pass supersedes to replace it", id)
	}

	var oldPath string
	if p.Supersedes != "" {
		oldPath = filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(p.Supersedes, ".md"))+".md")
		if _, err := os.Stat(oldPath); err != nil {
			return "", fmt.Errorf("supersedes: no note %q in the %s scope", p.Supersedes, p.Scope)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("Wrote %s (%s scope, status %s) to %s.", id, p.Scope, status, path)
	if oldPath != "" {
		if err := markSuperseded(oldPath, id); err != nil {
			return msg, fmt.Errorf("wrote the new note but could not mark %s superseded: %w", p.Supersedes, err)
		}
		msg += fmt.Sprintf(" Marked %s as superseded by it (kept for history).", p.Supersedes)
	}
	if p.Scope == "project" {
		msg += " Next: commit it on a branch and open a pull request so the domain owner can review it."
	}
	return msg, nil
}

// at normalizes a GitHub handle to the "@name" form used in front matter.
func at(h string) string {
	h = strings.TrimSpace(h)
	if h == "" || strings.HasPrefix(h, "@") {
		return h
	}
	return "@" + h
}

// markSuperseded marks the note at path as replaced by newID. It edits only
// the status and superseded_by lines (adding them if absent) and leaves the
// rest of the file exactly as its author wrote it, so the change reviews as a
// two-line diff. Only top-level keys match: an indented line inside a
// multi-line value is never taken for a key. The file is left untouched if
// the edited note would no longer parse.
func markSuperseded(path, newID string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return errors.New("missing front matter")
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return errors.New("front matter not closed")
	}
	header, rest := text[4:4+end], text[4+end:]
	lines := strings.Split(header, "\n")
	set := func(key, val string) {
		for i, l := range lines {
			if k, _, ok := strings.Cut(l, ":"); ok && strings.TrimRight(k, " \t") == key {
				lines[i] = key + ": " + val
				return
			}
		}
		lines = append(lines, key+": "+val)
	}
	set("status", "superseded")
	set("superseded_by", newID)
	out := []byte("---\n" + strings.Join(lines, "\n") + rest)
	if _, err := note.Parse(out); err != nil {
		return fmt.Errorf("marking as superseded would break the note: %w", err)
	}
	return os.WriteFile(path, out, 0o644)
}

// Feedback records in the usage log whether a note helped with a task, with
// an optional comment, and returns an acknowledgement for the agent. An id
// without a scope prefix is taken to be a project note, the scope agents
// most often rate.
func (a *App) Feedback(id string, helpful bool, comment string) string {
	if !strings.Contains(id, ":") {
		id = "project:" + id
	}
	a.Usage.Add(usage.Event{Kind: "feedback", NoteID: id, Helpful: &helpful, Comment: comment})
	return "Thanks, recorded."
}

// Lint checks the notes in every scope and returns the issues found. Files
// that cannot be parsed become errors too. With strict set, overdue reviews
// are errors rather than warnings.
func (a *App) Lint(strict bool) []lint.Issue {
	ns, errs := a.Cfg.LoadAll()
	var issues []lint.Issue
	for _, e := range errs {
		issues = append(issues, lint.Issue{Path: "", Severity: "error", Message: e.Error()})
	}
	return append(issues, lint.Notes(ns, lint.Options{StrictReview: strict})...)
}
