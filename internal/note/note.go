// Package note parses and writes lesson notes: Markdown files with a small
// YAML-style front matter header.
//
// Only the subset of YAML that notes need is supported, so the project has no
// dependencies: `key: value` scalars and inline lists like `[a, b, "c d"]`.
package note

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Allowed values for the enumerated fields. Lint, propose and the MCP tool
// schemas all read these lists, so they are the single place to add a value.
var (
	Types    = []string{"business-rule", "decision", "gotcha", "playbook", "reference"}
	Statuses = []string{"active", "superseded", "disputed", "draft"}
	Scopes   = []string{"personal", "project", "org"}
)

// Note is one lesson, as parsed from a Markdown file. The exported fields
// mirror the front matter keys; Fields keeps every raw value, so callers can
// read keys this type does not model.
type Note struct {
	ID    string // path relative to its root, without ".md", e.g. "billing/refund-approval"
	Path  string // absolute file path
	Scope string // personal | project | org (from the root it was loaded from)

	Title        string
	Type         string
	Status       string
	Domain       string
	Tags         []string
	When         string
	Owner        string
	Author       string
	ApprovedBy   string
	Created      string
	ReviewBy     string
	SupersededBy string
	Evidence     []string

	Fields map[string]string // every raw front matter value, including unknown keys
	Body   string
}

// Hash returns a hex SHA-256 of the note's searchable content. It changes
// whenever SearchText does, which makes it a safe key for cached embeddings.
func (n *Note) Hash() string {
	h := sha256.Sum256([]byte(n.SearchText()))
	return hex.EncodeToString(h[:])
}

// SearchText returns the text that search indexes: title, "when", tags,
// domain and body. The title and "when" come first because they carry the
// most signal about when the lesson applies.
func (n *Note) SearchText() string {
	return strings.Join([]string{n.Title, n.When, strings.Join(n.Tags, " "), n.Domain, n.Body}, "\n")
}

// Summary returns the one-line form used in maps: the title, followed by the
// "when" sentence if there is one.
func (n *Note) Summary() string {
	s := n.Title
	if n.When != "" {
		s += " — when: " + n.When
	}
	return s
}

// Parse reads a note from the contents of a file: a front matter block
// between "---" lines, then a Markdown body. It accepts CRLF line endings,
// blank lines, "#" comments and unknown keys, and fails only on structure it
// cannot read. Parse does not validate values; that is lint's job. ID, Path
// and Scope are left for Load to fill in.
func Parse(data []byte) (*Note, error) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	text := string(data)
	if !strings.HasPrefix(text, "---\n") {
		return nil, errors.New("missing front matter: file must start with a '---' line")
	}
	rest := text[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil, errors.New("front matter is not closed with a '---' line")
	}
	header := rest[:end]
	body := strings.TrimPrefix(rest[end+4:], "\n")

	n := &Note{Fields: map[string]string{}, Body: strings.TrimSpace(body)}
	sc := bufio.NewScanner(strings.NewReader(header))
	line := 0
	for sc.Scan() {
		line++
		raw := sc.Text()
		if strings.TrimSpace(raw) == "" || strings.HasPrefix(strings.TrimSpace(raw), "#") {
			continue
		}
		k, v, ok := strings.Cut(raw, ":")
		if !ok {
			return nil, fmt.Errorf("front matter line %d: expected 'key: value'", line)
		}
		n.Fields[strings.TrimSpace(k)] = stripComment(strings.TrimSpace(v))
	}

	f := n.Fields
	n.Title = unquote(f["title"])
	n.Type = unquote(f["type"])
	n.Status = unquote(f["status"])
	n.Domain = unquote(f["domain"])
	n.Tags = parseList(f["tags"])
	n.When = unquote(f["when"])
	n.Owner = unquote(f["owner"])
	n.Author = unquote(f["author"])
	n.ApprovedBy = unquote(f["approved_by"])
	n.Created = unquote(f["created"])
	n.ReviewBy = unquote(f["review_by"])
	n.SupersededBy = unquote(f["superseded_by"])
	n.Evidence = parseList(f["evidence"])
	if s := unquote(f["scope"]); s != "" {
		n.Scope = s
	}
	return n, nil
}

// Load reads every note under root and tags it with scope, giving each an ID
// from its path relative to root ("billing/refund-approval"). Files and
// folders whose names start with "_" or "." (templates, drafts, caches) and
// README.md files are skipped. A missing root is an empty scope, not an
// error. Files that fail to parse are reported in the error list and do not
// stop the rest from loading. Notes are returned sorted by ID.
func Load(root, scope string) ([]*Note, []error) {
	var notes []*Note
	var errs []error
	if root == "" {
		return nil, nil
	}
	if _, err := os.Stat(root); err != nil {
		return nil, nil // a missing scope is simply empty
	}
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		name := d.Name()
		if p != root && (strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(name, ".md") || strings.EqualFold(name, "README.md") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		n, err := Parse(data)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p, err))
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		n.ID = filepath.ToSlash(strings.TrimSuffix(rel, ".md"))
		n.Path = p
		n.Scope = scope
		notes = append(notes, n)
		return nil
	})
	sort.Slice(notes, func(i, j int) bool { return notes[i].ID < notes[j].ID })
	return notes, errs
}

// Render returns the file contents for a note. Fields always appear in the
// same order, and empty ones are left out, so that rewriting a note produces
// a small, reviewable diff. Values are quoted only where Parse needs it.
func Render(n *Note) string {
	var b strings.Builder
	b.WriteString("---\n")
	w := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
	}
	w("title", quote(n.Title))
	w("type", n.Type)
	w("status", n.Status)
	w("domain", n.Domain)
	w("tags", renderList(n.Tags))
	w("when", quote(n.When))
	w("owner", quote(n.Owner))
	w("author", quote(n.Author))
	w("approved_by", quote(n.ApprovedBy))
	w("created", n.Created)
	w("review_by", n.ReviewBy)
	w("superseded_by", quote(n.SupersededBy))
	w("evidence", renderList(n.Evidence))
	b.WriteString("---\n\n")
	b.WriteString(strings.TrimSpace(n.Body))
	b.WriteString("\n")
	return b.String()
}

// Slugify turns a title into a lower-case, hyphen-separated slug of letters
// and digits, at most 60 characters long, for use as a file name. It returns
// "" when s has no letters or digits.
func Slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	return out
}

// stripComment removes a trailing " # comment" from a front matter value,
// leaving a "#" inside quotes or inside a word (as in "C#") alone.
func stripComment(s string) string {
	var q rune
	for i, r := range s {
		switch {
		case q != 0 && r == q:
			q = 0
		case q == 0 && (r == '"' || r == '\''):
			q = r
		case q == 0 && r == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return strings.TrimSpace(s[:i])
		}
	}
	return s
}

// unquote removes one pair of matching single or double quotes around s.
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}

// quote wraps s in double quotes when it contains characters that Parse
// would otherwise read as YAML syntax, such as ":" or a leading "@". Double
// quotes inside s become single quotes, since there is no escape syntax.
func quote(s string) string {
	if s == "" {
		return ""
	}
	if strings.ContainsAny(s, ":#[]{},\"'") || strings.HasPrefix(s, "@") || strings.HasPrefix(s, "-") {
		return `"` + strings.ReplaceAll(s, `"`, `'`) + `"`
	}
	return s
}

// parseList reads an inline list such as `[a, "b, c", d]`, respecting quotes
// around items that contain commas. A bare value without brackets is read as
// a comma-separated list, and empty items are dropped.
func parseList(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" || s == "[]" {
		return nil
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	var out []string
	var cur strings.Builder
	var q rune
	for _, r := range s {
		switch {
		case q != 0 && r == q:
			q = 0
		case q == 0 && (r == '"' || r == '\''):
			q = r
		case q == 0 && r == ',':
			if v := strings.TrimSpace(cur.String()); v != "" {
				out = append(out, v)
			}
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if v := strings.TrimSpace(cur.String()); v != "" {
		out = append(out, v)
	}
	return out
}

// renderList writes xs as an inline list that parseList reads back unchanged.
func renderList(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = quote(x)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Contains reports whether v is in xs.
func Contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
