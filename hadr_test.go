package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Gate at the PR, link at the commit", "gate-at-the-pr-link-at-the-commit"},
		{"Go over Rust", "go-over-rust"},
		{"  --Weird__ Title!!  ", "weird-title"},
		{"UPPER case 123", "upper-case-123"},
		{"", "untitled"},
		{"日本語のタイトル", "untitled"},
		{strings.Repeat("very long title ", 10), "very-long-title-very-long-title-very-long-title-very-long-ti"},
	}
	for _, c := range cases {
		if got := slugify(c.in); got != c.want {
			t.Errorf("slugify(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"infra/**", "infra/main.tf", true},
		{"infra/**", "infra/modules/vpc/main.tf", true},
		{"infra/**", "infra", true},
		{"infra/**", "infrastructure/main.tf", false},
		{"**/values*.yaml", "deploy/prod/values-prod.yaml", true},
		{"**/values*.yaml", "values.yaml", true},
		{"**/values*.yaml", "deploy/config.yaml", false},
		{"*.go", "main.go", true},
		{"*.go", "cmd/main.go", false},
		{"go.mod", "go.mod", true},
		{"go.mod", "sub/go.mod", false},
	}
	for _, c := range cases {
		if got := matchGlob(c.pattern, c.path); got != c.want {
			t.Errorf("matchGlob(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func TestNextID(t *testing.T) {
	dir := t.TempDir()
	if got := nextID(dir); got != 1 {
		t.Errorf("nextID(empty) = %d, want 1", got)
	}
	if got := nextID(filepath.Join(dir, "missing")); got != 1 {
		t.Errorf("nextID(missing dir) = %d, want 1", got)
	}
	for _, name := range []string{"0001-first.md", "0003-third.md", "index.md", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := nextID(dir); got != 4 {
		t.Errorf("nextID = %d, want 4 (gaps don't refill, non-records don't count)", got)
	}
}

func TestParseTrailerValue(t *testing.T) {
	cases := []struct {
		in      string
		id      string
		escaped bool
		wantErr bool
	}{
		{"0042", "0042", false, false},
		{" 42 ", "0042", false, false},
		{"none — refactor only, no new choice", "", true, false},
		{"none - rename sweep", "", true, false},
		{"none: dep bump", "", true, false},
		{"none", "", false, true},
		{"none —  ", "", false, true},
		{"banana", "", false, true},
		{"", "", false, true},
		// values merely starting with "none" are NOT the escape hatch
		{"nonexistent", "", false, true},
		{"nonesuch excuse", "", false, true},
		{"none42", "", false, true},
		{"nonetheless fine", "", false, true},
	}
	for _, c := range cases {
		id, escaped, err := parseTrailerValue(c.in)
		if (err != nil) != c.wantErr || id != c.id || escaped != c.escaped {
			t.Errorf("parseTrailerValue(%q) = (%q, %v, %v), want (%q, %v, err=%v)",
				c.in, id, escaped, err, c.id, c.escaped, c.wantErr)
		}
	}
}

func TestParseNameStatusZ(t *testing.T) {
	// git diff --name-status -z: status and paths are NUL-separated; renames
	// and copies carry two paths (old, then new).
	raw := "A\x00infra/vpc.tf\x00M\x00main.go\x00R100\x00old/name.md\x00new/name.md\x00D\x00gone.txt\x00"
	want := []FileChange{
		{Status: 'A', Path: "infra/vpc.tf"},
		{Status: 'M', Path: "main.go"},
		{Status: 'R', OldPath: "old/name.md", Path: "new/name.md"},
		{Status: 'D', Path: "gone.txt"},
	}
	if got := parseNameStatusZ(raw); !reflect.DeepEqual(got, want) {
		t.Errorf("parseNameStatusZ = %+v, want %+v", got, want)
	}
	if got := parseNameStatusZ(""); got != nil {
		t.Errorf("parseNameStatusZ(empty) = %+v, want nil", got)
	}
}

func TestParseNumstatZ(t *testing.T) {
	// Normal entry, a rename (empty path + two NUL fields), and a binary
	// file ("-" counts zero).
	raw := "10\t2\tmain.go\x005\t5\t\x00old.txt\x00moved.txt\x00-\t-\tlogo.png\x00"
	want := map[string]int{"main.go": 12, "moved.txt": 10, "logo.png": 0}
	if got := parseNumstatZ(raw); !reflect.DeepEqual(got, want) {
		t.Errorf("parseNumstatZ = %v, want %v", got, want)
	}
}

func TestMissingSections(t *testing.T) {
	filled := "## Context\n\nWhy.\n\n## Decision\n\nWhat.\n\n## Consequences\n"
	if m := missingSections(filled); len(m) != 0 {
		t.Errorf("missingSections(filled) = %v, want none", m)
	}
	blank := "## Context\n\n## Decision\n\n## Options considered\n\n## Consequences\n"
	if m := missingSections(blank); len(m) != 2 {
		t.Errorf("missingSections(blank template) = %v, want [Context Decision]", m)
	}
	half := "## Context\n\nSome context here.\n\n## Decision\n\n## Consequences\n"
	if m := missingSections(half); len(m) != 1 || m[0] != "Decision" {
		t.Errorf("missingSections(half) = %v, want [Decision]", m)
	}
}

func TestParseRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "0007-use-postgres.md")
	content := `---
type: decision
title: "Use Postgres: not MySQL"
status: accepted
date: 2026-07-10
supersedes: null
tags: [storage, infra]
---

## Context

We need a database.
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	rec, err := parseRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	if rec.ID != "0007" || rec.Title != "Use Postgres: not MySQL" || rec.Status != "accepted" ||
		rec.Date != "2026-07-10" || len(rec.Tags) != 2 {
		t.Errorf("parseRecord = %+v", rec)
	}

	if _, err := parseRecord(path); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "0008-no-frontmatter.md")
	os.WriteFile(bad, []byte("just prose\n"), 0o644)
	if _, err := parseRecord(bad); err == nil {
		t.Error("parseRecord should reject a file without frontmatter")
	}
}
