# Architecture

One idea rules everything: **git is the database; hadr is a disciplined
read/write head on top of it.** The diff is the data-entry form, PR review is
the validation step, the merge is the acceptance event, history is the audit
trail. Everything hadr does must reinforce that loop; anything that leaves it
(binary stores, servers, local state) is out by design (record 0007).

## Data flow

```
           WRITE PATH                            READ PATH

  a decision gets made                humans: cat, decisions/index.md,
        │                                     git blame → trailer → why
        ▼                             agents: hadr query / show, index.json
   hadr new ──► decisions/NNNN-title.md ────────────┐
        │        (markdown + YAML frontmatter,      │
        ▼         immutable once merged)            │
   commit on a branch                               │
        │                                           │
        ▼                                           │
   hadr check [base] ──► required CI check ──► merge = acceptance
        │                                           │
        └── advisory trailer "Decision: NNNN" ──────┘
            on implementing commits (convenience link,
            not the knowledge carrier — record 0006)
```

## The three layers (functional core, imperative shell)

```
   IMPERATIVE SHELL                      FUNCTIONAL CORE
   (touches the world, decides nothing)  (decides everything, touches nothing)

   main.go   subcommand dispatch         gate.go    every gate rule: triggers,
   git.go    THE ONLY file that                     pass conditions, trailer
             executes git; all paths                and diff parsing — pure,
             NUL-separated (-z)                     table-tested functions
   check.go  thin glue: fetch via        record.go  frontmatter parsing, ids,
             git.go, judge via gate.go,             slugs, templates
             print the verdict           config.go  hadr.yaml contract,
   index.go  generated views                        strict parsing, defaults
   query.go  ranked search
```

Two invariants keep the layers honest:

- **git.go decides nothing; gate.go touches nothing.** Any rule you can
  state ("a blank record does not count") lives in gate.go as a pure
  function with a table test. Any process call lives in git.go.
- **Verdicts never depend on the local checkout.** check reads file contents
  and record listings from the git trees of the range (`HEAD`, base tip,
  merge-base), not from the working directory.

Why this split is not decoration: two independent reviews of the first
scaffold found that *all* critical bugs lived in the layer that mixed
decision logic with git plumbing, and *none* in the pure, tested functions.
The boundary between pure and impure predicted the bug locations exactly.

## Gate semantics (record 0006)

`hadr check [base]` resolves the base (argument → origin's default branch →
main/master), computes the merge-base with HEAD, then:

- **file triggers** read the merge-base diff — only this branch's own work;
- **trailers** are read from this branch's own commits, parsed by git's
  trailer machinery (prose lines starting "Decision:" don't count);
- **pass** requires an added record with non-empty Context and Decision and
  a fresh id — or a valid trailer (existing id, or `none — <reason>`);
- **record deletions/renames fail any diff** — immutability is enforced, not
  aspirational;
- any malformed trailer fails the check: the escape-hatch log doubles as
  trigger-calibration data and must stay clean.

## Testing strategy

- Pure functions: table tests in hadr_test.go — adding a rule means adding
  rows.
- The git boundary: gate_integration_test.go builds throwaway repos and
  replays every reviewed failure mode (base advanced, rogue branch, blank
  record, index-touch, deletion, escape hatch, prefix-escape, prose
  trailers, unicode paths, duplicate ids) as a regression suite.

## Deliberate absences

No database (0007), no server, no daemon, no state outside the repo, no
GitHub API dependency (GitHub is only where the check is made *required*),
no CLI framework, no packages — flat `package main`, stdlib + yaml.v3
(record 0005).
