package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hariya99/team-memory/internal/note"
)

func write(t *testing.T, dir, id, text string) {
	t.Helper()
	p := filepath.Join(dir, id+".md")
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const good = `---
title: A good lesson
type: gotcha
status: active
when: Doing the thing
owner: "@a"
approved_by: "@a"
created: 2026-01-01
review_by: 2027-01-01
---

## Lesson
x

## Why
y
`

func run(t *testing.T, files map[string]string, now string) []Issue {
	t.Helper()
	dir := t.TempDir()
	for id, text := range files {
		write(t, dir, id, text)
	}
	ns, errs := note.Load(dir, "project")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	tm, _ := time.Parse("2006-01-02", now)
	return Notes(ns, Options{Now: tm})
}

func has(issues []Issue, sev, substr string) bool {
	for _, i := range issues {
		if i.Severity == sev && strings.Contains(i.Message, substr) {
			return true
		}
	}
	return false
}

func TestGoodNoteIsClean(t *testing.T) {
	if is := run(t, map[string]string{"a/good": good}, "2026-06-01"); len(is) != 0 {
		t.Fatalf("unexpected issues: %v", is)
	}
}

func TestExamplesAreClean(t *testing.T) {
	ns, _ := note.Load("../../examples/acme-shop/knowledge", "project")
	now, _ := time.Parse("2006-01-02", "2026-12-01")
	for _, i := range Notes(ns, Options{Now: now}) {
		t.Errorf("%v", i)
	}
}

func TestProblemsAreReported(t *testing.T) {
	unapproved := strings.Replace(good, "approved_by: \"@a\"\n", "", 1)
	badType := strings.Replace(good, "type: gotcha", "type: musing", 1)
	brokenLink := strings.Replace(good, "status: active", "status: superseded\nsuperseded_by: a/missing", 1)
	secret := strings.Replace(good, "x\n", "token ghp_abcdefghijklmnopqrstuvwxyz0123456789\n", 1)
	is := run(t, map[string]string{
		"a/unapproved": unapproved, "a/badtype": badType, "a/link": brokenLink, "a/secret": secret, "a/old": good,
	}, "2027-02-01")
	for _, want := range []struct{ sev, msg string }{
		{"error", "approved_by"},
		{"error", "type \"musing\""},
		{"error", "does not match any note"},
		{"error", "GitHub token"},
		{"warning", "review overdue"},
	} {
		if !has(is, want.sev, want.msg) {
			t.Errorf("missing %s %q in %v", want.sev, want.msg, is)
		}
	}
}

func TestSecrets(t *testing.T) {
	for _, s := range []string{
		"-----BEGIN RSA PRIVATE KEY-----",
		"key AKIAABCDEFGHIJKLMNOP",
		"password = hunter2hunter2",
		"postgres://app:s3cretpw@db:5432/x",
		"sk-ant-abcdefghijklmnopqrstuvwxyz",
	} {
		if len(Secrets(s)) == 0 {
			t.Errorf("missed secret in %q", s)
		}
	}
	for _, s := range []string{
		"the key lives in the payments vault",
		"set password via the PASSWORD env var",
		"see https://github.com/acme/shop/pull/412",
	} {
		if f := Secrets(s); len(f) > 0 {
			t.Errorf("false positive %v in %q", f, s)
		}
	}
}
