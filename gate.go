package main

// The gate's decision logic. Everything in this file is a pure function over
// data — no git, no filesystem, no clock — so every rule stays one table-test
// away from proof. git.go fetches, check.go glues, this file decides.

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CommitTrailers is one commit's hash and its Decision-trailer values, as
// parsed by git itself — only real trailer-block lines count, never prose
// that happens to start with "Decision:".
type CommitTrailers struct {
	Hash   string
	Values []string
}

// FileChange is one row of `git diff --name-status`.
type FileChange struct {
	Status  byte   // A(dded), M(odified), D(eleted), R(enamed), C(opied), ...
	Path    string // the new path for renames and copies
	OldPath string // only set for renames and copies
}

// splitNul splits NUL-separated git output, dropping empty fields.
func splitNul(raw string) []string {
	var out []string
	for _, f := range strings.Split(raw, "\x00") {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// parseNameStatusZ parses `git diff --name-status -z` output. Statuses R and
// C are followed by two paths (old, new); everything else by one.
func parseNameStatusZ(raw string) []FileChange {
	fields := splitNul(raw)
	var changes []FileChange
	for i := 0; i < len(fields); i++ {
		status := fields[i][0]
		if status == 'R' || status == 'C' {
			if i+2 >= len(fields) {
				break
			}
			changes = append(changes, FileChange{Status: status, OldPath: fields[i+1], Path: fields[i+2]})
			i += 2
			continue
		}
		if i+1 >= len(fields) {
			break
		}
		changes = append(changes, FileChange{Status: status, Path: fields[i+1]})
		i++
	}
	return changes
}

// parseNumstatZ parses `git diff --numstat -z` into path → changed lines.
// Binary files (reported as "-") count zero; renames map to the new path,
// which numstat emits as two extra NUL fields after an empty path.
func parseNumstatZ(raw string) map[string]int {
	fields := splitNul(raw)
	lines := make(map[string]int)
	for i := 0; i < len(fields); i++ {
		parts := strings.SplitN(fields[i], "\t", 3)
		if len(parts) != 3 {
			continue
		}
		added, _ := strconv.Atoi(parts[0])
		deleted, _ := strconv.Atoi(parts[1])
		p := parts[2]
		if p == "" {
			if i+2 >= len(fields) {
				break
			}
			p = fields[i+2]
			i += 2
		}
		lines[p] = added + deleted
	}
	return lines
}

// matchGlob supports the three shapes hadr.yaml needs and nothing else:
// "dir/**" matches everything under dir, "**/name" matches by basename at
// any depth (name may use *), anything else is a plain path.Match pattern.
func matchGlob(pattern, p string) bool {
	if prefix, ok := strings.CutSuffix(pattern, "/**"); ok {
		return p == prefix || strings.HasPrefix(p, prefix+"/")
	}
	if base, ok := strings.CutPrefix(pattern, "**/"); ok {
		matched, _ := path.Match(base, path.Base(p))
		return matched
	}
	matched, _ := path.Match(pattern, p)
	return matched
}

func matchAny(patterns []string, p string) bool {
	for _, pat := range patterns {
		if matchGlob(pat, p) {
			return true
		}
	}
	return false
}

// validGlob rejects malformed patterns at config-load time; a bad pattern
// would otherwise silently never match, disabling a rule.
func validGlob(pattern string) bool {
	p := strings.TrimSuffix(pattern, "/**")
	p = strings.TrimPrefix(p, "**/")
	_, err := path.Match(p, "probe")
	return err == nil
}

// validTrailerKey keeps the configured trailer usable both in commit
// messages and inside git's --format=%(trailers:key=...) syntax.
func validTrailerKey(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		alpha := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !alpha && (i == 0 || r != '-') {
			return false
		}
	}
	return true
}

func underDir(p, dir string) bool {
	if p == "" {
		return false
	}
	return p == dir || strings.HasPrefix(p, dir+"/")
}

// pathTrigger returns which file matched which trigger pattern, if any.
func pathTrigger(patterns, files []string) (file, pattern string, ok bool) {
	for _, f := range files {
		for _, pat := range patterns {
			if matchGlob(pat, f) {
				return f, pat, true
			}
		}
	}
	return "", "", false
}

func hasAdded(changes []FileChange) bool {
	for _, c := range changes {
		if c.Status == 'A' {
			return true
		}
	}
	return false
}

// requiredSections must carry prose for a record to satisfy the gate — an
// empty template captures no knowledge.
var requiredSections = []string{"## Context", "## Decision"}

func missingSections(content string) []string {
	var missing []string
	for _, h := range requiredSections {
		if !sectionFilled(content, h) {
			missing = append(missing, strings.TrimPrefix(h, "## "))
		}
	}
	return missing
}

func sectionFilled(content, heading string) bool {
	_, rest, ok := strings.Cut(content, heading)
	if !ok {
		return false
	}
	if next := strings.Index(rest, "\n## "); next >= 0 {
		rest = rest[:next]
	}
	return strings.TrimSpace(rest) != ""
}

// evaluateAddedRecords judges each record file added in the range: it must
// carry actual knowledge (filled sections) and an id not already taken on
// the base — parallel branches minting the same next id must not merge.
func evaluateAddedRecords(changes []FileChange, baseRecords map[string]string, contents map[string]string) (satisfied, problems []string) {
	for _, c := range changes {
		if c.Status != 'A' {
			continue
		}
		name := path.Base(c.Path)
		id := recordID(name)
		if id == "" {
			continue // not a record file (index.md, assets, …)
		}
		if existing := baseRecords[id]; existing != "" {
			problems = append(problems, fmt.Sprintf("record id %s already exists on the base (%s) — renumber %s", id, existing, name))
			continue
		}
		if missing := missingSections(contents[c.Path]); len(missing) > 0 {
			problems = append(problems, fmt.Sprintf("added record %s has empty sections (%s) — a blank template captures no knowledge", name, strings.Join(missing, ", ")))
			continue
		}
		satisfied = append(satisfied, fmt.Sprintf("adds record %s", name))
	}
	return satisfied, problems
}

// evaluateTrailers judges every trailer value in the range. headRecords maps
// record id → filename at the head of the range, so verdicts don't depend on
// the local checkout. Any malformed value is a problem: the trailer log
// doubles as calibration data, so bad values must not rot it.
func evaluateTrailers(trailers []CommitTrailers, key string, headRecords map[string]string, recordsDir string) (satisfied, problems []string) {
	for _, c := range trailers {
		for _, v := range c.Values {
			id, escaped, err := parseTrailerValue(v)
			switch {
			case err != nil:
				problems = append(problems, fmt.Sprintf("commit %s: %v", c.Hash, err))
			case escaped:
				satisfied = append(satisfied, fmt.Sprintf("commit %s: %s: %s (escape hatch)", c.Hash, key, strings.TrimSpace(v)))
			case headRecords[id] == "":
				problems = append(problems, fmt.Sprintf("commit %s: trailer references record %s, which does not exist in %s/", c.Hash, id, recordsDir))
			default:
				satisfied = append(satisfied, fmt.Sprintf("commit %s: %s: %s (%s)", c.Hash, key, id, headRecords[id]))
			}
		}
	}
	return satisfied, problems
}

// parseTrailerValue classifies a Decision trailer value: a record id like
// "0042" (returned zero-padded), or the escape hatch "none — <reason>".
func parseTrailerValue(v string) (id string, escaped bool, err error) {
	v = strings.TrimSpace(v)
	if rest, ok := strings.CutPrefix(v, "none"); ok && noneBoundary(rest) {
		if strings.TrimLeft(rest, " \t:—–-") == "" {
			return "", false, errors.New(`the escape hatch needs a logged reason: "none — <why>"`)
		}
		return "", true, nil
	}
	if n, aerr := strconv.Atoi(v); aerr == nil && n > 0 {
		return fmt.Sprintf("%04d", n), false, nil
	}
	return "", false, fmt.Errorf(`unrecognized trailer value %q (want a record id like 0042, or "none — <reason>")`, v)
}

// noneBoundary requires a separator (or nothing) after "none", so values
// like "nonexistent" are not mistaken for the escape hatch.
func noneBoundary(rest string) bool {
	if rest == "" {
		return true
	}
	switch r, _ := utf8.DecodeRuneInString(rest); r {
	case ' ', '\t', ':', '-', '—', '–':
		return true
	}
	return false
}
