---
type: decision
title: "Adopt hadr for decision records"
status: accepted
date: 2026-07-10
supersedes: null
tags: [meta, format]
---

## Context

With agents writing most of the code, decisions become the scarce artifact and
code the cheap one. Git versions the code; nothing versions the why. Decision
context lives in chat logs, PR threads and heads, where it is unqueryable and
decays.

## Decision

Adopt hadr. Decisions are recorded as versioned markdown files in this
directory — YAML frontmatter for machines, MADR-style prose for humans — and
`hadr check` gates decision-shaped changes on the presence of a record or a
`Decision:` commit trailer. Records are immutable: a change of mind is a new
record that supersedes the old one, never an edit.

## Options considered

- **Wiki / docs site** — unversioned relative to the code, drifts, dies.
- **Issue tracker** — captures debate, not the durable outcome; hard to query
  from a checkout.
- **ADRs without tooling** — the format without the gate; records stop being
  written the first busy week.

## Consequences

- Every significant change is one `git log --grep` away from its rationale.
- Writing the record is a merge-blocking step; the escape hatch
  (`Decision: none — <reason>`) exists so the gate bends instead of breaking.
