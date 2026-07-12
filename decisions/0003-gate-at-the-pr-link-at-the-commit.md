---
type: decision
title: "Gate at the PR, link at the commit"
status: accepted
date: 2026-07-10
supersedes: null
tags: [enforcement, git]
---

## Context

A gate that can be bypassed silently will be, and a link that requires editing
old records breaks their immutability. The enforcement point and the linking
point need choosing separately.

## Decision

Enforce at the PR: `hadr check <range>` runs as a GitHub required status
check, because hooks are `--no-verify`-able and CI is not. The same binary
also runs as an advisory pre-push hook for earlier feedback.

Link at the commit: implementing commits carry a git trailer
(`Decision: 0042`). Commits point at decisions, NEVER the reverse.

## Options considered

- **Enforce via git hooks only** — one flag (`--no-verify`) defeats it.
- **Links inside the record** ("implemented by abc123") — requires editing
  accepted records, destroying immutability, and goes stale the moment a
  fix-up commit lands.
- **PR-required check + commit trailer** ✓

## Consequences

- `git log --grep "Decision: 0042"` returns the full implementation history of
  a decision; `git blame` → commit → trailer → the why.
- Records stay immutable: superseded, never edited.
- Repos not on GitHub need an equivalent required-check mechanism; the CLI
  itself is host-agnostic.
