# HANDOFF — hadr bootstrap

> Written 2026-07-10 by a Claude session in the recrutauto devcontainer, for
> continuation in a fresh VSCode window on this repo. Read top to bottom; this
> is the full context. Delete this file once the README/SPEC carry the content.

## What hadr is

**One tool, one job: no significant change merges without its decision record.**

Philosophical role: hadr **ingests, organises and stores knowledge** — and that
knowledge must be **queryable FAST by both models and humans** (not SQL-fast;
`cat`-and-grep-fast, load-into-LLM-context-fast).

Origin: with agents writing most code, **decisions become the scarce artifact
and code the cheap one**. Git versions code; nothing versions the *why*.
hadr is the missing version control for decisions.

## Decisions already made (become `decisions/0001..0004` when scaffolding)

1. **Records are versioned markdown** — MADR-style ADRs with YAML frontmatter,
   in `decisions/` per repo. Immutable: superseded, never edited.
2. **Go over Rust.** Criterion was user benefit: both give a single static
   binary; users benefit most from a tool that ships and stays maintained, and
   the author is learning from zero — Go = days to productivity, trivial
   cross-compile. (beads, the closest tool in spirit, is also Go.)
3. **Gate at the PR, link at the commit.** The *enforcement* is PR-grained
   (GitHub required check — hooks are `--no-verify`-able, CI is not), with the
   same binary also running as an advisory pre-push hook. The *link* is a git
   trailer `Decision: 0042` on implementing commits — commits point at
   decisions, NEVER the reverse (keeps records immutable; makes
   `git log --grep "Decision: 0042"` return the full implementation history,
   and `git blame` → commit → trailer → the why).
4. **One YAML rules everything** (`hadr.yaml` at repo root): trigger paths /
   diff size / labels, exemptions, records dir, trailer name. A **logged escape
   hatch** (`Decision: none — <reason>`) is mandatory design — gates without a
   legitimate exit get bypassed illegitimately and die; the escape-hatch log
   doubles as trigger-calibration data.
5. **KISS**: flat `package main`, stdlib only + `gopkg.in/yaml.v3`. No cobra,
   no framework. Public repo (nothing sensitive ever lives here). MIT license.

## CLI surface (design, not yet built)

```
hadr init                 scaffold hadr.yaml + decisions/ + record 0001
hadr new <title>          create next-numbered record from template
hadr check <git-range>    the gate: fail if diff is decision-shaped but unrecorded
hadr index                regenerate decisions/index.md (post-merge, never blocking)
hadr query <terms...>     ranked full-text search over records
hadr version
```

`check` semantics: `git diff --name-only <range>` → drop exempt paths → if any
file matches `triggers.paths` OR diff exceeds `triggers.size`, the diff is
decision-shaped → pass only if the diff adds/updates a file under `decisions/`,
OR any commit in range carries a `Decision:` trailer (including the
`Decision: none — reason` escape hatch).

## hadr.yaml sketch

```yaml
version: 1
records: decisions/
trailer: Decision
triggers:
  paths: ["src/domain/**", "infra/**", "**/values*.yaml"]
  size: { files: 15, lines: 500 }
exempt:
  paths: ["docs/**", "**/*.md"]
```

## Record format sketch (goes in SPEC.md)

```markdown
---
type: decision
title: <title>
status: proposed   # proposed | accepted | superseded
date: 2026-07-10
supersedes: null   # or a record id
tags: []
---
## Context
## Decision
## Options considered
## Consequences
```

## Prior art (verified alive 2026-07-10) — steal, don't depend

- **MADR** (adr/madr) — the record format. Adopt the shape.
- **beads** (steveyegge/beads, Go) — agent-first git-backed work graph; closest
  in spirit; study its CLI ergonomics.
- **github/spec-kit** — versions *intent before code*; complementary
  (hadr versions *choices after deliberation*).
- **OKF** (GoogleCloudPlatform/knowledge-catalog `okf/SPEC.md`) — steal the
  frontmatter contract + regenerated `index.md` progressive-disclosure idea.
- log4brains is stale (2024); adr-tools is finished-but-stale. No tool does the
  gate — that's hadr's gap to fill.

## Planned layout (~400 LOC total, flat for learnability)

```
main.go        subcommand dispatch (stdlib, no cobra)
config.go      hadr.yaml load + defaults
record.go      nextID, slugify, cmdNew, cmdInit, frontmatter parsing
check.go       cmdCheck (git diff + KISS glob matcher: "dir/**" prefix, "**/x" basename)
index.go       cmdIndex
query.go       cmdQuery (naive term-count ranking, title-weighted, top 10 + snippet)
hadr_test.go   tests for nextID / slugify / glob matcher
```

## State as of this handoff

- ✅ Repo created: https://github.com/dltsmith-org/hadr (public, empty except this file)
- ✅ Design validated in conversation; flow diagram committed to the recrutauto
  knowledge base: `.knowledge/resources/architecture/18-knowledge-gate-flow.drawio`
- ✅ **Scaffold built (2026-07-12)**: all six subcommands implemented per the
  planned layout; `go vet` + `go test` clean. Dogfooded: `hadr init` run on
  this repo, records 0001–0005 written (the 4 decisions above + KISS as 0005),
  index generated, gate verified end-to-end (fail / escape hatch / bad
  trailer / record link / exempt paths all behave as designed).
- ✅ `.devcontainer/` committed — Go via devcontainer feature (no manual install),
  Claude persistence/continuity pattern ported from the RecrutAuto workspace
  (host-mounted `~/.claude`, repo mounted at host path, dedicated
  `~/.claude.devcontainer-hadr.json` auth copy).
  **Clone the repo ON THE HOST Mac (e.g. `/Users/hanyakoury/projects/hadr`) and
  open THAT in VSCode** — chat/memory continuity is keyed by the absolute path,
  so a container-internal clone would get a separate, ephemeral history.
- ⚠️ `gh` is authenticated as `dltsmith` with push rights on `dltsmith-org`

## Next steps, in order

1. ~~Scaffold the layout above~~ ✅ done 2026-07-12
2. ~~Dogfood: `hadr init` on hadr itself; write records~~ ✅ done (0001–0005)
3. ~~README (philosophy + usage + learning map) + MIT LICENSE~~ ✅ done
   2026-07-12. Remaining: SPEC.md (record format + trailer convention) + go CI
   workflow (vet + test + a `hadr check` job gating hadr with hadr).
   Workflow rule from Hany: never commit on main — branch, PR, he merges.
4. Dry-run calibration: replay `hadr check` over the last ~30 merged PRs of the
   infra repo to validate the trigger rules before proposing hadr as an org
   standard (feeds the paved-road chantier).

Implementation notes for step 3+: trailer values accept one record id per
`Decision:` line (or `none — reason`); malformed trailers fail the gate by
design (0004). The glob matcher supports `dir/**`, `**/name`, and plain
`path.Match` — no middle `**`; document that in SPEC.md.

Update 2026-07-12 (after two adversarial agent reviews): gate redesigned and
code restructured — `hadr check [base]` (merge-base semantics), pass requires
an *added, filled* record (squash-proof carrier; trailers demoted to links),
record deletion/rename always fails, strict YAML, functional-core/imperative-
shell split (gate.go pure / git.go only exec point), integration harness
replaying every review finding. See records 0006–0007 and ARCHITECTURE.md.
Next big items: SPEC.md, CI workflow, then the agent interface (hadr show,
--json, index.json, status/tag filters) and trigger calibration.
