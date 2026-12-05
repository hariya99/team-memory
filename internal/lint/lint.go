// Package lint checks notes before they are shared: required fields, allowed
// values, links between notes, review dates and leaked secrets.
package lint

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/hariya99/team-memory/internal/note"
)

// Issue is one problem found in a note.
type Issue struct {
	Path     string
	Severity string // "error" or "warning"
	Message  string
}

// String formats the issue as "path: severity: message", the layout editors
// and CI logs recognise as a file location.
func (i Issue) String() string { return fmt.Sprintf("%s: %s: %s", i.Path, i.Severity, i.Message) }

// secretPatterns recognise the credentials most often pasted by mistake.
// Each name is shown to the user, so it should say what kind of secret was
// found.
var secretPatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"private key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
	{"AWS access key", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"GitHub token", regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{30,}\b|\bgithub_pat_[A-Za-z0-9_]{40,}\b`)},
	{"Slack token", regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}\b`)},
	{"API key", regexp.MustCompile(`\bsk-(?:proj-|ant-)?[A-Za-z0-9_-]{20,}\b`)},
	{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{"JWT", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`)},
	{"password or secret assignment", regexp.MustCompile(`(?i)\b(password|passwd|secret|api[_-]?key|access[_-]?token|client[_-]?secret)\b\s*[:=]\s*["']?[^\s"'<>{}$]{8,}`)},
	{"connection string with password", regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^\s:/@]+:[^\s@/]{3,}@`)},
}

// dateRe matches the YYYY-MM-DD dates used in front matter.
var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Options control which checks are strict.
type Options struct {
	Now          time.Time // the date reviews are checked against; time.Now when zero
	StrictReview bool      // overdue review_by is an error instead of a warning
}

// Notes checks each note and returns every issue found, sorted by path.
//
// Errors are problems that make a note unfit to share: missing required
// fields, unknown types or statuses, unapproved shared notes, broken
// superseded_by links, bad dates and possible secrets. Warnings point at notes
// that work but could be better: an overdue review, a missing "## Why"
// section, an over-long "when" or a duplicate title within a scope.
func Notes(notes []*note.Note, opts Options) []Issue {
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	ids := map[string]bool{}
	titles := map[string]string{}
	var issues []Issue
	for _, n := range notes {
		ids[n.ID] = true
	}
	for _, n := range notes {
		add := func(sev, format string, a ...any) {
			issues = append(issues, Issue{n.Path, sev, fmt.Sprintf(format, a...)})
		}
		for _, f := range []struct{ name, val string }{
			{"title", n.Title}, {"type", n.Type}, {"status", n.Status}, {"when", n.When},
			{"owner", n.Owner}, {"created", n.Created}, {"review_by", n.ReviewBy},
		} {
			if f.val == "" {
				add("error", "missing required field %q", f.name)
			}
		}
		if n.Type != "" && !note.Contains(note.Types, n.Type) {
			add("error", "type %q must be one of %s", n.Type, strings.Join(note.Types, ", "))
		}
		if n.Status != "" && !note.Contains(note.Statuses, n.Status) {
			add("error", "status %q must be one of %s", n.Status, strings.Join(note.Statuses, ", "))
		}
		if n.Status == "draft" && n.Scope != "personal" {
			add("error", "drafts belong in your personal scope; shared notes must be approved (status active)")
		}
		if (n.Status == "active" || n.Status == "disputed") && n.Scope != "personal" && n.ApprovedBy == "" {
			add("error", "shared notes need approved_by: the person who confirmed this lesson")
		}
		if n.Status == "superseded" {
			if n.SupersededBy == "" {
				add("error", "superseded notes need superseded_by: the ID of the note that replaces it")
			} else if !ids[n.SupersededBy] {
				add("error", "superseded_by %q does not match any note ID", n.SupersededBy)
			}
		}
		if n.SupersededBy != "" && n.Status != "superseded" {
			add("warning", "superseded_by is set but status is %q", n.Status)
		}
		for _, d := range []struct{ name, val string }{{"created", n.Created}, {"review_by", n.ReviewBy}} {
			if d.val != "" && !dateRe.MatchString(d.val) {
				add("error", "%s must be a date like 2026-12-31", d.name)
			}
		}
		if n.ReviewBy != "" && dateRe.MatchString(n.ReviewBy) && n.Status != "superseded" {
			if t, err := time.Parse("2006-01-02", n.ReviewBy); err == nil && t.Before(opts.Now) {
				sev := "warning"
				if opts.StrictReview {
					sev = "error"
				}
				add(sev, "review overdue since %s: ask %s to confirm, update or supersede it", n.ReviewBy, orDash(n.Owner))
			}
		}
		if strings.TrimSpace(n.Body) == "" {
			add("error", "note has no body: say what to do and why")
		} else if !strings.Contains(strings.ToLower(n.Body), "## why") {
			add("warning", "no '## Why' section: lessons without reasons get misapplied")
		}
		if len(n.When) > 200 {
			add("warning", "'when' is long; keep it to one sentence so search matches it well")
		}
		key := n.Scope + "\x00" + strings.ToLower(n.Title)
		if prev, ok := titles[key]; ok && n.Title != "" {
			add("warning", "same title as %s", prev)
		} else {
			titles[key] = n.Path
		}
		raw, err := os.ReadFile(n.Path)
		if err == nil {
			for _, name := range Secrets(string(raw)) {
				add("error", "possible %s: remove it (link to where it lives instead)", name)
			}
		}
	}
	sort.SliceStable(issues, func(a, b int) bool { return issues[a].Path < issues[b].Path })
	return issues
}

// Secrets returns the names of the kinds of secret that text appears to
// contain, such as "AWS access key", or nil if it looks clean. It is used both
// by lint and to refuse writing a proposed lesson.
func Secrets(text string) []string {
	var found []string
	for _, p := range secretPatterns {
		if p.re.MatchString(text) {
			found = append(found, p.name)
		}
	}
	return found
}

// orDash names the owner in a message, or says "the owner" when none is set.
func orDash(s string) string {
	if s == "" {
		return "the owner"
	}
	return s
}
