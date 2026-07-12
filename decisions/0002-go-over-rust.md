---
type: decision
title: "Go over Rust"
status: accepted
date: 2026-07-10
supersedes: null
tags: [language, tooling]
---

## Context

hadr needs a language. Both finalists produce the thing that matters for a
CLI users adopt casually: a single static binary with trivial cross-compile.
The author is learning either language from zero.

## Decision

Go.

The criterion was user benefit, not language merit: users benefit most from a
tool that ships and stays maintained. Go means days to productivity instead of
weeks, and the performance ceiling of Rust buys nothing for a tool whose hot
path is globbing a `git diff`.

## Options considered

- **Rust** — same single-binary story, but weeks to productivity for a
  from-zero author; the safety and speed premiums are wasted on this workload.
- **Python / Node** — fastest to write, but no static binary; install friction
  kills casual adoption of a gate tool.
- **Go** ✓ — beads (steveyegge/beads), the closest tool in spirit, is also Go;
  proof the choice fits the niche.

## Consequences

- Cross-compiling release binaries for mac/linux/windows is one `go build` loop.
- Contributors get a mainstream, low-ceremony codebase.
- We accept Go's blandness as a feature: nothing in this repo should be clever.
