---
type: decision
title: "KISS: flat package main, stdlib plus yaml only"
status: accepted
date: 2026-07-10
supersedes: null
tags: [architecture, dependencies]
---

## Context

hadr is a few hundred lines of Go serving one job, written by an author
learning Go and read by contributors who should understand the whole tool in
one sitting. It is also a public repo intended as a learning artifact.

## Decision

Flat `package main`, one file per concern (`config.go`, `record.go`,
`check.go`, `index.go`, `query.go`). Dependencies: the standard library plus
`gopkg.in/yaml.v3`, nothing else. No cobra, no framework. Public repo
(nothing sensitive ever lives here), MIT license.

## Options considered

- **cobra/viper CLI framework** — a large dependency tree to dispatch six
  subcommands that a `switch` handles in forty lines.
- **internal/ package structure** — indirection with nothing to hide; flat
  files map one-to-one onto concepts.
- **Zero dependencies (hand-rolled YAML)** — YAML parsing is exactly the code
  one should not write; yaml.v3 is the one earned dependency.

## Consequences

- The whole tool reads top-to-bottom in under an hour; each file teaches one
  thing.
- If hadr ever outgrows flat files, that restructuring is itself
  decision-shaped and gets a record superseding this one.
