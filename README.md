# hadr

**One tool, one job: no significant change merges without its decision record.**

With agents writing most of the code, decisions become the scarce artifact and
code the cheap one. Git versions the code; nothing versions the *why* — it
decays in chat logs, PR threads, and heads. hadr is the missing version
control for decisions:

- **Records** — decisions live in your repo as plain markdown files
  (`decisions/0042-use-postgres.md`): YAML frontmatter for machines,
  MADR-style prose for humans. Immutable — a change of mind is a new record
  that supersedes the old one, never an edit. Queryable at `cat`-and-grep
  speed, by humans and by models loading them into context.
- **The gate** — `hadr check [base]` fails when a branch's work is
  *decision-shaped* (touches paths you declared significant, or exceeds a
  size limit) but adds no filled-in record. Run it as a required CI check;
  hooks can be `--no-verify`'d, CI cannot. hadr computes the merge-base with
  the base branch itself — no git range syntax to learn.
- **The link** — implementing commits can carry a git trailer,
  `Decision: 0042`. Commits point at decisions, never the reverse, so
  `git log --grep "Decision: 0042"` returns a decision's implementation
  history, and `git blame` → commit → trailer → the why. The record file is
  the durable knowledge carrier (it survives squash-merge; trailers don't).

This repo dogfoods itself: [decisions/](decisions/index.md) holds the records
of hadr's own design, and `hadr check` gates hadr's PRs.

## Try it in five minutes

```sh
git clone https://github.com/dltsmith-org/hadr && cd hadr
go build -o hadr .        # Go 1.22+, one dependency (yaml.v3)
go test ./...
```

Then in any git repo (a throwaway one works fine):

```sh
hadr init                              # scaffolds hadr.yaml + decisions/ + record 0001
$EDITOR hadr.yaml                      # declare which paths are decision-shaped
git add -A && git commit -m "adopt hadr"

git switch -c my-feature               # work happens on a branch, like a PR would
# make a change that matches a trigger path, commit it, then:
hadr check main                        # FAIL — decision-shaped, no record

# three ways to pass:
hadr new "Use Postgres over MySQL"     # 1. write the record (fill Context + Decision!),
                                       #    commit it with the change — the normal path
git commit --allow-empty -m "decision link" -m "Decision: 1"   # 2. link an existing record
git commit --allow-empty -m "decision link" -m "Decision: none — dep bump, no choice made"  # 3. escape hatch
```

In CI, `hadr check` with no argument compares HEAD to origin's default
branch. Fetch full history (`fetch-depth: 0` on GitHub Actions) so the
merge-base exists.

The escape hatch is deliberate design, not a loophole: gates without a
legitimate exit get bypassed illegitimately and die. Every escape needs a
reason, permanently in the git log — and `hadr check` rejects a bare
`Decision: none`, so the escape log stays clean enough to double as data for
tuning your triggers.

## Commands

| command | what it does |
|---|---|
| `hadr init` | scaffold `hadr.yaml` + `decisions/` + record 0001 |
| `hadr new <title>` | create the next-numbered record from the template |
| `hadr check [base]` | the gate — exit 1 if the branch is decision-shaped but unrecorded |
| `hadr index` | regenerate `decisions/index.md` (post-merge, never blocking) |
| `hadr query <terms...>` | ranked full-text search over records |

## Configuration

One YAML rules everything — `hadr.yaml` at the repo root:

```yaml
version: 1
records: decisions/     # where records live
trailer: Decision       # the commit trailer name
triggers:               # what makes a change decision-shaped
  paths: ["src/domain/**", "infra/**", "**/values*.yaml"]
  size: { files: 15, lines: 500 }    # 0 disables a limit
exempt:
  paths: ["**/*.md"]    # never counts toward triggers (can't hide decisions/ though)
```

Glob support is deliberately minimal: `dir/**` (everything under dir),
`**/name` (basename match at any depth, `*` allowed), and plain
[path.Match](https://pkg.go.dev/path#Match) patterns.

## Learning map

The codebase is a flat `package main`, sized to be read in one sitting; each
file teaches one thing.

| file | teaches |
|---|---|
| [main.go](main.go) | six subcommands dispatched by a `switch` — no CLI framework |
| [config.go](config.go) | the `hadr.yaml` contract; strict parsing so typos can't disable the gate |
| [record.go](record.go) | frontmatter parsing, record template, `init`/`new` |
| [gate.go](gate.go) | the functional core: every gate rule as a pure, table-tested function |
| [git.go](git.go) | the imperative shell: the only file that talks to git |
| [check.go](check.go) | thin orchestration — fetch via git.go, decide via gate.go |
| [index.go](index.go) | the regenerated table-of-contents |
| [query.go](query.go) | naive term-count ranking — grep-fast beats clever |
| [hadr_test.go](hadr_test.go) | table-driven tests for the pure functions |
| [gate_integration_test.go](gate_integration_test.go) | throwaway-repo tests for every gate failure mode |

The reasoning behind the layering is in [ARCHITECTURE.md](ARCHITECTURE.md).

## Status

Alpha. The six subcommands work and are dogfooded here; SPEC.md, CI, and
trigger calibration against real repo history are in flight. Feedback welcome
— especially where the gate fires when it shouldn't, or stays quiet when it
should fire.

## License

[MIT](LICENSE)
