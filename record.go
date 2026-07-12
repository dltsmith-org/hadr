package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Record is one decision: YAML frontmatter between --- fences, then a
// markdown body. Records are immutable once accepted — a change of mind is a
// new record with supersedes set, never an edit.
type Record struct {
	ID         string   `yaml:"-"` // "0042", from the filename
	Path       string   `yaml:"-"`
	Type       string   `yaml:"type"`
	Title      string   `yaml:"title"`
	Status     string   `yaml:"status"` // proposed | accepted | superseded
	Date       string   `yaml:"date"`
	Supersedes string   `yaml:"supersedes"`
	Tags       []string `yaml:"tags"`
	Body       string   `yaml:"-"`
}

// parseRecord reads one record file. Frontmatter is mandatory: the file must
// open with "---\n" and close the header with a bare "---" line.
func parseRecord(path string) (Record, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Record{}, err
	}
	text, ok := strings.CutPrefix(string(raw), "---\n")
	if !ok {
		return Record{}, fmt.Errorf("%s: missing frontmatter (file must start with ---)", path)
	}
	head, body, ok := strings.Cut(text, "\n---\n")
	if !ok {
		return Record{}, fmt.Errorf("%s: unterminated frontmatter (no closing ---)", path)
	}

	rec := Record{Path: path}
	if err := yaml.Unmarshal([]byte(head), &rec); err != nil {
		return Record{}, fmt.Errorf("%s: bad frontmatter: %w", path, err)
	}
	rec.ID = recordID(filepath.Base(path))
	rec.Body = strings.TrimSpace(body)
	return rec, nil
}

// recordID extracts "0042" from "0042-some-title.md"; "" if the name doesn't
// follow the convention.
func recordID(name string) string {
	id, _, ok := strings.Cut(name, "-")
	if !ok || len(id) != 4 {
		return ""
	}
	if _, err := strconv.Atoi(id); err != nil {
		return ""
	}
	return id
}

// loadRecords returns all records in dir, sorted by id. Files that don't
// match the NNNN-title.md convention (like index.md) are ignored.
func loadRecords(dir string) ([]Record, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var records []Record
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || recordID(e.Name()) == "" {
			continue
		}
		rec, err := parseRecord(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records, nil
}

// nextID returns 1 + the highest record id in dir; 1 if dir is empty or absent.
func nextID(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 1
	}
	max := 0
	for _, e := range entries {
		if id := recordID(e.Name()); id != "" {
			if n, _ := strconv.Atoi(id); n > max {
				max = n
			}
		}
	}
	return max + 1
}

// slugify turns a title into a filename-safe ASCII slug.
func slugify(title string) string {
	var b strings.Builder
	pending := false // a hyphen is owed before the next character
	for _, r := range strings.ToLower(title) {
		alnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if !alnum {
			pending = b.Len() > 0
			continue
		}
		if pending {
			b.WriteByte('-')
			pending = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// yamlString double-quotes a value so titles with :, #, quotes etc. stay
// valid YAML.
func yamlString(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

func recordTemplate(title, status, date string) string {
	return fmt.Sprintf(`---
type: decision
title: %s
status: %s
date: %s
supersedes: null
tags: []
---

## Context

## Decision

## Options considered

## Consequences
`, yamlString(title), status, date)
}

func today() string {
	return time.Now().Format("2006-01-02")
}

// writeRecord creates a record file, refusing to overwrite.
func writeRecord(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func cmdNew(title string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.Records, 0o755); err != nil {
		return err
	}
	path := filepath.Join(cfg.Records, fmt.Sprintf("%04d-%s.md", nextID(cfg.Records), slugify(title)))
	if err := writeRecord(path, recordTemplate(title, "proposed", today())); err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

const defaultConfig = `version: 1

# Where decision records live, and the git trailer that links implementing
# commits to them (e.g. "Decision: 0042" in a commit message).
records: decisions/
trailer: Decision

# A change is decision-shaped — and must carry a record or a trailer to pass
# 'hadr check' — when any changed file matches triggers.paths, or the diff
# exceeds triggers.size. Zero disables a size limit.
triggers:
  paths: []          # e.g. ["src/domain/**", "infra/**", "**/values*.yaml"]
  size: { files: 15, lines: 500 }

# Changes only touching these paths never trigger the gate. (The records
# directory itself always satisfies the gate, even if exempted here.)
exempt:
  paths: ["**/*.md"]
`

const firstRecordBody = `## Context

With agents writing most of the code, decisions become the scarce artifact and
code the cheap one. Git versions the code; nothing versions the why. Decision
context lives in chat logs, PR threads and heads, where it is unqueryable and
decays.

## Decision

Adopt hadr. Decisions are recorded as versioned markdown files in this
directory — YAML frontmatter for machines, MADR-style prose for humans — and
` + "`hadr check`" + ` gates decision-shaped changes on the presence of a record or a
` + "`Decision:`" + ` commit trailer. Records are immutable: a change of mind is a new
record that supersedes the old one, never an edit.

## Options considered

- **Wiki / docs site** — unversioned relative to the code, drifts, dies.
- **Issue tracker** — captures debate, not the durable outcome; hard to query
  from a checkout.
- **ADRs without tooling** — the format without the gate; records stop being
  written the first busy week.

## Consequences

- Every significant change is one ` + "`git log --grep`" + ` away from its rationale.
- Writing the record is a merge-blocking step; the escape hatch
  (` + "`Decision: none — <reason>`" + `) exists so the gate bends instead of breaking.
`

func cmdInit() error {
	if _, err := os.Stat(configFile); err == nil {
		return fmt.Errorf("%s already exists", configFile)
	}
	if err := os.WriteFile(configFile, []byte(defaultConfig), 0o644); err != nil {
		return err
	}

	dir := "decisions"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	title := "Adopt hadr for decision records"
	path := filepath.Join(dir, fmt.Sprintf("0001-%s.md", slugify(title)))
	content := strings.Replace(recordTemplate(title, "accepted", today()),
		"## Context\n\n## Decision\n\n## Options considered\n\n## Consequences\n", firstRecordBody, 1)
	if err := writeRecord(path, content); err != nil {
		return err
	}

	fmt.Printf("scaffolded %s and %s/\n", configFile, dir)
	fmt.Printf("  %s\n", path)
	fmt.Println("next: set triggers.paths in hadr.yaml, then wire 'hadr check' into CI")
	return nil
}
