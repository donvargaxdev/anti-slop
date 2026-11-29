# 5. Building block view

The code is engines and slices (decision 11 in `docs/decisions/`): a shared domain is an
engine, with its port and adapters beneath it, and a command is a slice that uses engines
through their ports. `docs/go.md` lists the packages and the import rules that hold them.

| Block | Path | What it holds | May import | Held by |
| --- | --- | --- | --- | --- |
| Assembly | `cmd/anti-slop` | `main` and `run`: the context, the interrupts, the adapters and kong's command model | everything of ours | `kong`; `architecture-check` lets it in |
| UI | `internal/cli` | `Precedence`, problems, flags, the JSON and plain answers, completion, interrupts | nothing of ours | `ui` |
| Rule | `internal/rules/comments` | The first rule, a `go/analysis` pass: a comment may only be one a tool reads | the standard library, the analysis framework | `rule`, `architecture-check` |
| Slice | `internal/slices/comments/command` | The `comments` command line, its `Query` and `Handler`, `Classify` and `Patterns` (the checked arguments) | `internal/cli`, the checker port | `command`, `architecture-check` |
| Checker port | `internal/engine/checking/port` | `Checker`, `Finding` and the sealed failures `Failed` and `Cancelled` | the standard library | `port`, `store-ports-io` |
| Checker fake and suite | `internal/engine/checking/port/porttest` | The in-memory `Checker` and `CheckerContract` | the standard library, the checker port | `porttest` |
| Slice adapter | `internal/slices/comments/loader` | Loads original source files with go list and runs a syntax rule | the checker port, a rule | `adapter` |
| Features | `features` | The scenarios and the harness of both drivers | the harness's own packages | the scenarios, not lint |

`internal/version` says what the build is, and `internal/release` is the library of the release
tools in `tools/bin`. Neither is a command.

Analyzer slices call the shared `Checker` port. They pass a context for cancellation
(decisions 7 and 8) and classify the port's failures for the shared UI. The UI prints the
problems and chooses the exit code (decision 13).
