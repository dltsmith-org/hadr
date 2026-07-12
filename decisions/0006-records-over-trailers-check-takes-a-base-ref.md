---
type: decision
title: "Records over trailers; check takes a base ref"
status: accepted
date: 2026-07-12
supersedes: null
tags: [enforcement, git, architecture]
---

## Context

Two independent adversarial reviews (a Go-focused one and a product-logic
one) converged on the same verdict before the first merge: the gate was
unsound. The `<git-range>` argument fed two git commands needing opposite
dot-semantics, so no invocation was correct once the base branch advanced;
any touch under `decisions/` (index regeneration, even deletion) satisfied
the gate; a blank template passed; values merely starting with "none" counted
as the escape hatch; and GitHub's default squash-merge destroys commit
trailers at merge time, silently voiding the "the why is in git forever"
promise on exactly the teams hadr targets. All critical bugs lived in the
untested git-plumbing layer; the tested pure functions had none.

## Decision

Three related changes, amending record 0003 (whose "gate at the PR" half
stands; its "link at the commit" half is demoted from carrier to
convenience):

1. **The record file, not the trailer, carries the knowledge.** The gate is
   satisfied primarily by an *added* `NNNN-*.md` with non-empty Context and
   Decision sections and no id collision with the base tip. Record files
   survive squash-merge; trailers do not. Trailers remain supported and
   validated (real git trailer parsing, existence checked against the range
   head), but they are a link, not the proof.
2. **`hadr check [base]` replaces `hadr check <git-range>`.** hadr resolves
   the base (argument, else origin's default branch, else main/master) and
   computes the merge-base itself: file triggers read the merge-base diff,
   trailers are read from the branch's own commits only. Range syntax is
   rejected with an explanation.
3. **Records are immutable in the strong sense.** Deleting or renaming a
   record is itself a gate failure in any diff; supersede instead. Editing
   an existing record neither satisfies nor fails the gate.

Structurally, the code follows "functional core, imperative shell": gate.go
holds every rule as a pure table-tested function, git.go is the only file
allowed to call git (NUL-separated output throughout), check.go glues them.
An integration harness builds throwaway repos and replays every review
finding as a regression test.

## Options considered

- **Keep the range argument, document it better** — no documentable value is
  correct; both natural invocations produce false verdicts.
- **Stamp trailers onto squash commits via a GitHub Action/bot** — keeps the
  commit link but requires GitHub API coupling; viable later as an add-on,
  not as the foundation.
- **Forbid squash-merge in adopting repos** — unenforceable precisely for
  the low-code teams hadr targets.

## Consequences

- CI must fetch enough history for a merge-base (e.g. `fetch-depth: 0`);
  the error message says so when it can't.
- `git log --grep "Decision: 0042"` remains useful on rebase/merge-commit
  workflows, and is best-effort under squash — the record file is the
  durable artifact either way.
- A blank or duplicate record now fails with a copy-pasteable remedy, so the
  "CI green, knowledge zero" path is closed.
