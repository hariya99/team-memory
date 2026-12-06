// Package note parses and writes lesson notes: Markdown files with a YAML
// front matter header.
//
// Parsing uses a full YAML parser, because people write front matter by hand
// and copy it from elsewhere: block lists, multi-line strings and escapes all
// work. Rendering is done here, field by field, so that files tm writes keep
// one stable layout and produce small diffs.
package note

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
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

	Fields map[string]string // every front matter value as text (see textValue), including unknown keys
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

// Parse reads a note from the contents of a file: a YAML front matter block
// between "---" lines, then a Markdown body. It accepts CRLF line endings,
// comments and unknown keys. It fails when the front matter is not valid
// YAML, is not a mapping of keys to values, or repeats a key; errors give
// the line number in the file. Parse does not validate values;
// that is lint's job. ID, Path and Scope are left for Load to fill in.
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
	// The leading newline stands for the opening "---" line, so that line
	// numbers in errors are line numbers in the file.
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("\n"+header), &doc); err != nil {
		return nil, fmt.Errorf(`front matter is not valid YAML (values with ": " or a leading "@" need quotes, as in owner: "@priya"): %w`, err)
	}
	lists := map[string][]string{}
	if len(doc.Content) > 0 {
		m := resolve(doc.Content[0])
		if m.Kind != yaml.MappingNode {
			return nil, errors.New("front matter must be 'key: value' lines")
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			k, v := m.Content[i].Value, resolve(m.Content[i+1])
			if _, dup := n.Fields[k]; dup {
				return nil, fmt.Errorf("line %d: key %q appears twice", m.Content[i].Line, k)
			}
			n.Fields[k] = textValue(v)
			lists[k] = listValue(v)
		}
	}

	f := n.Fields
	n.Title = f["title"]
	n.Type = f["type"]
	n.Status = f["status"]
	n.Domain = f["domain"]
	n.Tags = lists["tags"]
	n.When = f["when"]
	n.Owner = f["owner"]
	n.Author = f["author"]
	n.ApprovedBy = f["approved_by"]
	n.Created = f["created"]
	n.ReviewBy = f["review_by"]
	n.SupersededBy = f["superseded_by"]
	n.Evidence = lists["evidence"]
	if s := f["scope"]; s != "" {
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
// a small, reviewable diff. Values are quoted only where YAML needs it.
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

// resolve follows a YAML alias to the node it refers to, so that values
// written with anchors ("&x" and "*x") read like any other value.
func resolve(v *yaml.Node) *yaml.Node {
	for v.Kind == yaml.AliasNode && v.Alias != nil {
		v = v.Alias
	}
	return v
}

// textValue returns a front matter value as one string: a scalar as written,
// with quotes and escapes removed and without YAML's type conversion (so
// "2026-11-20" and "yes" stay text); null as ""; a list as its items joined
// with ", "; and a nested mapping as "".
func textValue(v *yaml.Node) string {
	switch v.Kind {
	case yaml.ScalarNode:
		if v.Tag == "!!null" {
			return ""
		}
		return strings.TrimSpace(v.Value)
	case yaml.SequenceNode:
		return strings.Join(listValue(v), ", ")
	}
	return ""
}

// listValue returns a front matter value as a list. A YAML list, inline
// ("[a, b]") or one item per line ("- a"), gives its items. A plain value is
// read as comma-separated, so "tags: a, b" works too. Empty items, null and
// nested mappings are dropped.
func listValue(v *yaml.Node) []string {
	var out []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	switch v.Kind {
	case yaml.ScalarNode:
		if v.Tag != "!!null" {
			for _, s := range strings.Split(v.Value, ",") {
				add(s)
			}
		}
	case yaml.SequenceNode:
		for _, item := range v.Content {
			if item = resolve(item); item.Kind == yaml.ScalarNode && item.Tag != "!!null" {
				add(item.Value)
			}
		}
	}
	return out
}

// quote returns s as a YAML scalar that reads back as exactly s, also inside
// an inline list. Text that YAML could misread (":", "#", brackets, commas,
// quotes, backslashes, a leading indicator such as "@" or "-", surrounding
// spaces, line breaks) is double-quoted with escapes; other text is left
// plain so that files stay easy to read.
func quote(s string) string {
	if s == "" || plain(s) {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// plain reports whether s can be written as a YAML plain scalar inside an
// inline list and read back unchanged: no surrounding spaces, no character
// with meaning in YAML, no leading indicator character, and not a spelling
// of null, which Parse reads as "".
func plain(s string) bool {
	if strings.TrimSpace(s) != s || strings.ContainsAny(s, ":#[]{},\"'\\") {
		return false
	}
	switch s {
	case "~", "null", "Null", "NULL":
		return false
	}
	if strings.ContainsAny(s[:1], "-?!&*|>%@`") {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// renderList writes xs as an inline list that Parse reads back unchanged.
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
