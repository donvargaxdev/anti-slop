# Working rules

If `TEMPLATE.md` exists, read it first: it holds what only this repository's own development
needs.

This project is a Go command line, `anti-slop`, for static analysis of Go code. Godog runs its
black-box scenarios in `features/` against the built binary.

Run `mise run map` first: it lists each package with its doc comment, which says where to
start in it. When you had to dig to find where something starts, add a line to that
package's doc comment. Then read the architecture
document's sections 1, 2 and 9: `docs/architecture/01-introduction-and-goals.md`,
`docs/architecture/02-architecture-constraints.md` and
`docs/architecture/09-architecture-decisions.md`, which indexes the decision records. Before
changing code, read sections 4, 5 and 8 too: `04-solution-strategy.md`,
`05-building-block-view.md` and `08-crosscutting-concepts.md`.
Follow [the engineering rules](docs/engineering.md) for every change. They cover design,
analyzer rules, code style, testing and dependencies across all stacks and interfaces.
Go's packages, boundary lists, tests and quality checks are in `docs/go.md`.
Rules for any configuration file a project owns are in `docs/CONFIG.md`.
The command line's contract and rules are in `docs/CLI.md`.

Do the work yourself and start no other agents.

## Decisions from the project owner (2026-12-05)

- “ok agreed on mise being the task runner, record it”. Define one-line tasks in
  `mise.toml` with the same names across projects (`test`, `lint`, `coverage`, `dev`).
  In JavaScript projects, keep the scripts in `package.json` and have the mise tasks call
  them. Use `mise run` as the entry point. Do not add Makefiles, just, or Task.
- “yaml > jsonc > json”. Use YAML when the tool accepts it, JSONC when it accepts JSON
  with comments, and strict JSON when it requires it. Keep `package.json` in strict JSON.
- “also agreed on keeping anti-slop and itos-cc separate”. itos-cc measures code.
  anti-slop configures repositories and enforces rules. `anti-slop init` pins and
  configures itos-cc.

## Decisions from the project owner (2026-12-08)

- Exact, cheap checks that never flag good work, such as doc size caps and import-graph
  rules, fail CI by default in `anti-slop init`, with an opt-out in `anti-slop.yaml`.
- Checks that involve judgment, such as Vale prose style, mutation and heuristic slop
  rules, stay report-only.
- anti-slop is licensed under the GNU AGPL v3.0 (`LICENSE`). Third-party dependencies keep
  their own licenses and notices.

## Changes and commits

- Specify behavior before building it. The command line's features and fixes follow its
  black-box scenarios in `features/`, with the failing steps committed first and the scenarios
  kept pending until then. Never add unspecified behavior or bend a scenario to fit the code.
- Write each commit header as a Conventional Commit, `type: subject`, because the release
  reads them. The body says what changed and why.
- Read `git status --short` before staging. Stage only explicit file paths: never a whole
  folder, `.`, `git add -A` or `git add -u`. Untracked files you did not make are someone
  else's work in progress.
- Never bypass hooks, force-push or rewrite published history. Never pipe a commit or push.
- Run slow gates through their configured hooks and CI, not by hand before committing. Fix a
  valid check's failure in the work, never by weakening the check. Stop on a wrong gate.

## Proposing lint rules

anti-slop holds rules that run inside each language's linter: golangci-lint analyzers for Go,
and an Oxlint JS plugin for TypeScript (#87), with upstream rules first.
Cross-file and whole-repository analysis belongs to itos-cc, over its tree-sitter parsers:
coverage floors, CRAP, duplication, mutation and test impact. A per-function limit a linter
can hold, such as function length, conditions or recursion, stays a lint rule here.

Before adding a lint rule, search the rule catalogs for golangci-lint, revive, go-critic,
Staticcheck, Semgrep and landmines. Record the prior-art search in the proposal issue. Name
the closest checks, the language and scope of each, and the concrete gap they leave. If an
open-source linter already implements the check, document how to enable the upstream check
in the issue. Implement only the behavior the existing checks leave uncovered.

For Go function length, golangci-lint's `funlen` can enforce a 70-line limit. Its settings
offer no exemption for case data in table-driven tests, so anti-slop keeps `funclen` for that
exemption.

For #6, landmines covers unsignaled polling and elapsed-time bounds in TypeScript. Its
flake-masking rule for #7 also targets TypeScript. For #12, revive's `time-naming` and
`epoch-naming` cover specific conventions in Go. The proposal covers unit or qualifier
placement more generally. The search found no matching Go check for these three proposals.
Keep #6, #7 and #12 open.

## Code boundaries

- Keep thin entry points over domain-owned behavior through ports. The domain knows no UI,
  filesystem implementation, JSON or exit codes.
- Each init check keeps its constants and registration in its own file; the shared init port
  (`internal/slices/init/port/project.go`) takes no per-check names. A PR that widens
  `shared_files_test.go`'s lists says why in its body.
- Test with fakes, never mocks, and give each port a contract suite that holds its fake and
  its adapters to the same behavior.
- Code differing by OS takes the OS as a value. Build tags hold only a call unavailable on one
  OS, with no mutation site; never branch on `runtime.GOOS` inside logic.
- Look for an existing library before building what one likely solves; settle the choice in
  the spec.
- Treat every input as hostile: a file, a flag, an environment variable, a path or a checkout.
- No credentials in fixtures, logs or committed files. Go vulnerability checks are not
  credential scans; the credential scan is `mise exec -- gitleaks dir . --redact`.
- Preserve third-party license notices, `CONTRIBUTORS.md` and the comments naming where
  harvested code came from. The project's license does not change its dependencies' licenses.

## Finishing

A change is done when its pushed head is green in CI. Mutation runs in CI on each
push, fresh over the commits it brings, and reports a surviving mutant or a line no test reaches
without failing the step (`--report-only`); a broken invocation still fails it. Read the report
and kill each surviving mutant with a test; only a truly equivalent mutant may be excepted, with a reason for the person to
review. Code a test does not reach needs a test, never an exception. Never reshape code merely
to remove mutation sites, hand-edit generated evidence or copy another project's mutation
cache.
