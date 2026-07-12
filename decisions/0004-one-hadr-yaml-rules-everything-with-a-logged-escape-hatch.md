---
type: decision
title: "One hadr.yaml rules everything, with a logged escape hatch"
status: accepted
date: 2026-07-10
supersedes: null
tags: [config, enforcement]
---

## Context

The gate needs to know when a diff is significant enough to demand a record,
and teams need to tune that without reading source. Separately: every gate
that lacks a legitimate exit gets bypassed illegitimately, then abandoned.

## Decision

A single `hadr.yaml` at the repo root configures everything: trigger paths,
diff size limits, exempt paths, records directory, trailer name.

A logged escape hatch is mandatory design, not a concession: the commit
trailer `Decision: none — <reason>` passes the gate, and the reason lands
permanently in the git log. That log doubles as calibration data — recurring
escape reasons mean the triggers are tuned wrong.

## Options considered

- **Config spread over CLI flags / env / repo settings** — undiscoverable,
  undiffable.
- **No escape hatch** — the gate gets `--no-verify`'d, admin-merged, or
  removed within a quarter.
- **Silent skip label** (e.g. a `no-adr` PR label) — an exit without a logged
  reason produces no calibration signal.

## Consequences

- `hadr check` refuses malformed trailers (e.g. `Decision: none` without a
  reason) so the log stays clean enough to be data.
- Tuning triggers is an ordinary reviewed change to `hadr.yaml` — itself
  decision-shaped, since `hadr.yaml` is a trigger path.
