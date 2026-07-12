package main

// Integration tests for the gate: every scenario builds a throwaway git repo
// and runs cmdCheck in-process. The two code reviews found that all critical
// bugs lived in the untested git layer — each of those findings is a
// scenario here, so none can come back silently.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const testConfig = `version: 1
records: decisions/
trailer: Decision
triggers:
  paths: ["infra/**"]
  size: { files: 0, lines: 0 }
exempt:
  paths: ["**/*.md"]
`

func filledRecord(title string) string {
	return fmt.Sprintf(`---
type: decision
title: "%s"
status: accepted
date: 2026-07-12
supersedes: null
tags: []
---

## Context

Enough context to count as knowledge.

## Decision

The decision itself.

## Options considered

- option a
- option b

## Consequences

- consequence
`, title)
}

type testRepo struct {
	t   *testing.T
	dir string
}

// newTestRepo builds a repo on branch main with hadr.yaml (infra/** trigger)
// and a filled record 0001 committed.
func newTestRepo(t *testing.T) *testRepo {
	t.Helper()
	r := &testRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.write("hadr.yaml", testConfig)
	r.write("decisions/0001-adopt-hadr.md", filledRecord("Adopt hadr"))
	r.commit("init")
	return r
}

func (r *testRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@test",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@test",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (r *testRepo) write(rel, content string) {
	r.t.Helper()
	full := filepath.Join(r.dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *testRepo) commit(msg string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
}

func (r *testRepo) branch(name string) {
	r.t.Helper()
	r.git("switch", "-q", "-c", name)
}

func (r *testRepo) switchTo(name string) {
	r.t.Helper()
	r.git("switch", "-q", name)
}

// check runs cmdCheck("main") from inside the repo and reports pass/fail.
func (r *testRepo) check() error {
	r.t.Helper()
	old, err := os.Getwd()
	if err != nil {
		r.t.Fatal(err)
	}
	if err := os.Chdir(r.dir); err != nil {
		r.t.Fatal(err)
	}
	defer os.Chdir(old)
	return cmdCheck("main")
}

// advanceMain adds a properly-recorded decision-shaped commit to main, so
// the base moves ahead of any branch cut earlier.
func (r *testRepo) advanceMain() {
	r.t.Helper()
	current := r.git("rev-parse", "--abbrev-ref", "HEAD")
	r.switchTo("main")
	r.write("infra/base-side.tf", "resource {}\n")
	r.write("decisions/0002-base-side-choice.md", filledRecord("Base side choice"))
	r.commit("main advances\n\nDecision: 2")
	r.switchTo(current[:len(current)-1]) // trim trailing newline
}

func TestGateInnocentBranchPassesAfterBaseAdvances(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("notes.txt", "just notes\n")
	r.commit("add notes")
	r.advanceMain()
	// Tip-vs-tip diffing would leak main's infra/ change (and its record)
	// into this branch's verdict; merge-base semantics must not.
	if err := r.check(); err != nil {
		t.Errorf("innocent branch failed after base advanced: %v", err)
	}
}

func TestGateRogueBranchFailsDespiteBaseSideRecords(t *testing.T) {
	r := newTestRepo(t)
	r.branch("rogue")
	r.write("infra/rogue.tf", "resource {}\n")
	r.commit("sneak infra change")
	r.advanceMain()
	// Main now contains records and trailers; none of them belong to this
	// branch and none may satisfy its gate.
	if err := r.check(); err == nil {
		t.Error("unrecorded decision-shaped branch passed (base-side records leaked in)")
	}
}

func TestGateAddedFilledRecordSatisfies(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("infra/vpc.tf", "resource {}\n")
	r.write("decisions/0002-use-a-vpc.md", filledRecord("Use a VPC"))
	r.commit("vpc + record")
	if err := r.check(); err != nil {
		t.Errorf("filled record did not satisfy the gate: %v", err)
	}
}

func TestGateBlankTemplateRecordFails(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("infra/vpc.tf", "resource {}\n")
	r.write("decisions/0002-changes.md", recordTemplate("changes", "proposed", "2026-07-12"))
	r.commit("vpc + blank record")
	if err := r.check(); err == nil {
		t.Error("blank template record satisfied the gate")
	}
}

func TestGateIndexTouchDoesNotSatisfy(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("infra/vpc.tf", "resource {}\n")
	r.write("decisions/index.md", "# regenerated\n")
	r.commit("vpc + index only")
	if err := r.check(); err == nil {
		t.Error("an index.md touch satisfied the gate")
	}
}

func TestGateRecordDeletionFails(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.git("rm", "-q", "decisions/0001-adopt-hadr.md")
	r.commit("delete a record")
	if err := r.check(); err == nil {
		t.Error("deleting a record passed the gate")
	}
}

func TestGateEscapeHatchPasses(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("infra/vpc.tf", "resource {}\n")
	r.commit("vpc\n\nDecision: none — throwaway test resource, no choice made")
	if err := r.check(); err != nil {
		t.Errorf("escape hatch did not pass: %v", err)
	}
}

func TestGateNonePrefixIsNotAnEscapeHatch(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("infra/vpc.tf", "resource {}\n")
	r.commit("vpc\n\nDecision: nonexistent cleanup task")
	if err := r.check(); err == nil {
		t.Error(`"Decision: nonexistent ..." passed as an escape hatch`)
	}
}

func TestGateProseDecisionLineIsIgnored(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("infra/vpc.tf", "resource {}\n")
	// The body paragraph mentions "Decision:" as prose; only the real
	// trailer block counts, and it references an existing record.
	r.commit("vpc\n\nDecision: TBD after we talk to the infra team — see notes.\n\nDecision: 1")
	if err := r.check(); err != nil {
		t.Errorf("prose Decision: line poisoned a valid trailer: %v", err)
	}
}

func TestGateUnicodePathTriggers(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("infra/café.tf", "resource {}\n")
	r.commit("unicode path")
	// Quoted-path output would hide this file from the trigger matcher.
	if err := r.check(); err == nil {
		t.Error("unicode path under infra/** did not trigger the gate")
	}
}

func TestGateDuplicateRecordIDFails(t *testing.T) {
	r := newTestRepo(t)
	r.branch("feature")
	r.write("infra/vpc.tf", "resource {}\n")
	r.write("decisions/0002-my-own-choice.md", filledRecord("My own choice"))
	r.commit("vpc + record 0002")
	r.advanceMain() // main now also has a 0002
	if err := r.check(); err == nil {
		t.Error("duplicate record id vs base tip passed the gate")
	}
}

func TestGateRangeArgumentRejected(t *testing.T) {
	r := newTestRepo(t)
	old, _ := os.Getwd()
	if err := os.Chdir(r.dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if err := cmdCheck("main..HEAD"); err == nil {
		t.Error("range syntax was accepted; check takes a single base ref")
	}
}

func TestConfigTypoRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hadr.yaml"), []byte("version: 1\ntrigers:\n  paths: [\"infra/**\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if _, err := loadConfig(); err == nil {
		t.Error(`misspelled "trigers:" was accepted — a typo must not silently disable the gate`)
	}
}
