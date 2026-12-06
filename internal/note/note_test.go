package note

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseAndRender(t *testing.T) {
	src := `---
title: "Refunds: older than 30 days need approval"
type: business-rule        # a comment
status: active
domain: billing
tags: [refunds, "finance team", approval]
when: Changing refund logic
owner: "@priya"
approved_by: "@priya"
created: 2026-11-20
review_by: 2027-05-20
evidence: ["PR #412", https://example.com/x]
custom: kept
---

## Lesson

Do the thing.
`
	n, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "Refunds: older than 30 days need approval" || n.Type != "business-rule" || n.Owner != "@priya" {
		t.Fatalf("bad fields: %+v", n)
	}
	if !reflect.DeepEqual(n.Tags, []string{"refunds", "finance team", "approval"}) {
		t.Fatalf("tags = %q", n.Tags)
	}
	if !reflect.DeepEqual(n.Evidence, []string{"PR #412", "https://example.com/x"}) {
		t.Fatalf("evidence = %q", n.Evidence)
	}
	if n.Fields["custom"] != "kept" || !strings.HasPrefix(n.Body, "## Lesson") {
		t.Fatalf("custom/body wrong: %q %q", n.Fields["custom"], n.Body)
	}

	again, err := Parse([]byte(Render(n)))
	if err != nil {
		t.Fatal(err)
	}
	if again.Title != n.Title || !reflect.DeepEqual(again.Tags, n.Tags) || again.Owner != n.Owner ||
		!reflect.DeepEqual(again.Evidence, n.Evidence) || again.Body != n.Body {
		t.Fatalf("round trip changed the note:\n%s", Render(n))
	}
}

// TestParseYAMLForms checks front matter written in YAML forms beyond the
// inline style tm renders: block lists, folded and literal strings, escapes,
// anchors, null and comma-separated plain lists.
func TestParseYAMLForms(t *testing.T) {
	src := `---
title: 'It''s a "quoted" title'
when: >
  Changing refund logic
  for old orders
tags:
  - refunds
  - &fin finance
evidence: [*fin]
owner: "\u0040priya"
domain: billing, payments
superseded_by: ~
created: 2026-11-20
approved_by: yes
---
Body
`
	n, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string][2]string{
		"title":         {n.Title, `It's a "quoted" title`},
		"when":          {n.When, "Changing refund logic for old orders"},
		"owner":         {n.Owner, "@priya"},
		"superseded_by": {n.SupersededBy, ""},
		"created":       {n.Created, "2026-11-20"},
		"approved_by":   {n.ApprovedBy, "yes"},
		"domain field":  {n.Fields["domain"], "billing, payments"},
		"tags field":    {n.Fields["tags"], "refunds, finance"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
	if !reflect.DeepEqual(n.Tags, []string{"refunds", "finance"}) {
		t.Errorf("tags = %q", n.Tags)
	}
	if !reflect.DeepEqual(n.Evidence, []string{"finance"}) {
		t.Errorf("evidence = %q", n.Evidence)
	}
}

// TestRenderRoundTrip checks that text YAML could misread survives Render
// and Parse unchanged, as a single value and as a list item.
func TestRenderRoundTrip(t *testing.T) {
	tricky := []string{
		`plain words`, `a: b`, `a #b`, `C#`, `[x]`, `{x}`, `a, b`, `"quoted"`, `it's`,
		`C:\temp\new`, `back\slash`, `@owner`, `- dash`, `-x`, `?q`, `!tag`, `&a`, `*a`,
		`|pipe`, `>fold`, `%pct`, "`tick`", ` padded `, "two\nlines", "tab\there",
		"bell\x07", `~`, `null`, `NULL`, `yes`, `123`, `2026-11-20`, `ünïcödé`,
	}
	for _, s := range tricky {
		in := &Note{Title: s, Tags: []string{s, "other"}, Body: "b"}
		out, err := Parse([]byte(Render(in)))
		if err != nil {
			t.Errorf("%q: %v\n%s", s, err, Render(in))
			continue
		}
		if out.Title != strings.TrimSpace(s) {
			t.Errorf("title %q came back as %q", s, out.Title)
		}
		if !reflect.DeepEqual(out.Tags, []string{strings.TrimSpace(s), "other"}) {
			t.Errorf("tag %q came back as %q", s, out.Tags)
		}
	}
}

// TestParseErrorLines checks that errors give line numbers in the file, not
// in the front matter.
func TestParseErrorLines(t *testing.T) {
	cases := map[string]string{
		"---\ntype: gotcha\ntitle: Refunds: old orders\n---\n": "line 3",
		"---\ntitle: a\nstatus: active\ntitle: b\n---\n":       "line 4",
	}
	for src, want := range cases {
		_, err := Parse([]byte(src))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want it to mention %q", src, err, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{
		"no front matter",
		"---\ntitle: x\n",
		"---\nnot a pair\n---\n",
		"---\ntitle: Refunds: old orders\n---\n", // unquoted ": " is invalid YAML
		"---\ntitle: a\ntitle: b\n---\n",         // repeated key
		"---\n- a list\n---\n",
	} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("expected error for %q", src)
		}
	}
}

func TestSlugify(t *testing.T) {
	if got := Slugify("Refunds > 30 days: need Finance approval!"); got != "refunds-30-days-need-finance-approval" {
		t.Fatalf("got %q", got)
	}
}
