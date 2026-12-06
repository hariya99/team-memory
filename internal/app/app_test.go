package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hariya99/team-memory/internal/search"
	"github.com/hariya99/team-memory/internal/store"
	"github.com/hariya99/team-memory/internal/usage"
)

func newApp(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()
	cfg := &store.Config{
		ProjectDir:  filepath.Join(root, "knowledge"),
		PersonalDir: filepath.Join(root, "personal"),
		StateDir:    filepath.Join(root, "state"),
	}
	return &App{Cfg: cfg, Usage: usage.Open(cfg.StateDir), Warn: func(s string) { t.Log(s) }}
}

var now = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)

func base() Proposal {
	return Proposal{
		Scope: "project", Title: "Refunds over 30 days need finance approval", Type: "business-rule",
		Domain: "Billing", Tags: []string{"refunds"}, When: "Changing refund logic",
		Lesson: "Route to the finance queue.", Why: "Audit requirement.", Owner: "priya", ApprovedBy: "priya",
	}
}

func TestProposeWritesALintCleanNote(t *testing.T) {
	a := newApp(t)
	msg, err := a.Propose(base(), now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "billing/refunds-over-30-days-need-finance-approval") {
		t.Fatalf("msg = %s", msg)
	}
	if is := a.Lint(false); len(is) != 0 {
		t.Fatalf("lint: %v", is)
	}
	rs := a.Search(search.Options{Query: "refund logic"})
	if len(rs) != 1 || rs[0].Note.ApprovedBy != "@priya" || rs[0].Note.ReviewBy != "2027-06-04" {
		t.Fatalf("results: %+v", rs)
	}
	text, err := a.Read("billing/refunds-over-30-days-need-finance-approval")
	if err != nil || !strings.Contains(text, "## Why") {
		t.Fatalf("read: %v %s", err, text)
	}
	stats, _ := a.Usage.Stats()
	if len(stats) != 1 || stats[0].Hits != 1 || stats[0].Reads != 1 {
		t.Fatalf("stats: %+v", stats)
	}
}

func TestProposeGuards(t *testing.T) {
	a := newApp(t)
	noApprover := base()
	noApprover.ApprovedBy = ""
	if _, err := a.Propose(noApprover, now); err == nil || !strings.Contains(err.Error(), "approved_by") {
		t.Fatalf("project note without approver: %v", err)
	}
	leaky := base()
	leaky.Example = "export AWS_KEY=AKIAABCDEFGHIJKLMNOP"
	if _, err := a.Propose(leaky, now); err == nil || !strings.Contains(err.Error(), "AWS access key") {
		t.Fatalf("secret not refused: %v", err)
	}
	if _, err := os.Stat(a.Cfg.ProjectDir); !os.IsNotExist(err) {
		t.Fatal("refused proposals must not write anything")
	}
	if _, err := a.Propose(base(), now); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Propose(base(), now); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate: %v", err)
	}
}

func TestPersonalDraftsAndSupersede(t *testing.T) {
	a := newApp(t)
	draft := base()
	draft.Scope, draft.ApprovedBy = "personal", ""
	if msg, err := a.Propose(draft, now); err != nil || !strings.Contains(msg, "status draft") {
		t.Fatalf("%v %s", err, msg)
	}

	if _, err := a.Propose(base(), now); err != nil {
		t.Fatal(err)
	}
	next := base()
	next.Title = "Refunds over 45 days need finance approval"
	next.Supersedes = "billing/refunds-over-30-days-need-finance-approval"
	if _, err := a.Propose(next, now); err != nil {
		t.Fatal(err)
	}
	if is := a.Lint(false); len(is) != 0 {
		t.Fatalf("lint after supersede: %v", is)
	}
	rs := a.Search(search.Options{Query: "refunds finance approval", Limit: 10})
	if len(rs) != 1 || !strings.Contains(rs[0].Note.ID, "45-days") {
		t.Fatalf("only the new note should be live: %v", rs)
	}
	old, _ := a.Read("project:billing/refunds-over-30-days-need-finance-approval")
	if !strings.Contains(old, "superseded by billing/refunds-over-45-days") {
		t.Fatalf("old note: %s", old)
	}
	if m := a.Map(true); strings.Contains(m, "30-days") || !strings.Contains(m, "45-days") {
		t.Fatalf("map:\n%s", m)
	}
}

// TestMarkSupersededEditsOnlyTopLevelKeys checks that markSuperseded changes
// the top-level status and superseded_by lines, leaves an indented line
// inside a multi-line value alone, and keeps the rest of the file as written.
func TestMarkSupersededEditsOnlyTopLevelKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.md")
	src := "---\ntitle: Old rule  # keep this comment\nwhen: >\n  status: of the order is pending\nstatus: active\n---\n\nBody\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := markSuperseded(path, "billing/new-rule"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := "---\ntitle: Old rule  # keep this comment\nwhen: >\n  status: of the order is pending\nstatus: superseded\nsuperseded_by: billing/new-rule\n---\n\nBody\n"
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
