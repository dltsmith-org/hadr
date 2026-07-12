---
type: decision
title: "Filesystem as the database"
status: accepted
date: 2026-07-12
supersedes: null
tags: [architecture, storage, agents]
---

## Context

Records must be queryable fast by humans and by models. The idea of keeping
a "proper" queryable database in the repo was considered seriously: real
full-text search, filters, and aggregations are attractive, and agents would
rather read one structured file than parse many.

## Decision

The markdown record files are the only source of truth, and the filesystem
is the database. Queryability comes from three things, in order:

1. **Frontmatter** — the YAML block at the top of each record is the
   machine-readable row; the prose below is the human/LLM payload.
2. **Generated plain-text views** — `hadr index` materializes views derived
   from frontmatter (`index.md` for humans; `index.json` for agents is the
   planned next view). Views are always regenerable, never authoritative,
   and never hand-edited.
3. **Structured CLI output** — `hadr show <id>`, `--json` flags and filters
   (planned) serve tool-calling agents better than SQL would.

Committed binary stores (SQLite or similar) are ruled out permanently: they
don't diff, don't merge, and hide the decision from PR review — the diff is
hadr's data-entry form and the review is its validation step.

## Options considered

- **Committed SQLite file as the record store** — unmergeable binary in git,
  unreviewable in PRs, opaque to `git blame`; breaks the core loop.
- **Derived, gitignored SQLite cache (the beads pattern)** — legitimate and
  proven, but solves a scale problem hadr does not have (hundreds of small
  files parse in milliseconds); the door stays open at zero cost because a
  cache derived from files can be added without changing them.
- **Hand-maintained JSON sidecars next to each record** — two sources of
  truth that drift apart at the first edit; still N files to read.

## Consequences

- Any tool — or any LLM with no tools at all — can consume the knowledge
  base with `cat`; agents get single-read access via generated views.
- If scale ever demands an index, it will be a derived cache added on top,
  recorded as a new decision; the record files themselves never change shape
  for a database's benefit.
