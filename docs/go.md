# Go design and quality

This guide adds what is specific to Go to `docs/engineering.md`, which it does not repeat.
It describes what this project actually holds and checks: the Go foundation and the command
line built on it. The command line's interface contract belongs in its own guide. The
policy is harvested from [itos-template](https://github.com/donvargax/itos-template) (its
decisions on thin layers over a domain, unit tests with fakes, rapid properties and the
OS as a value), adapted to this module with its owner's permission (`CONTRIBUTORS.md`).

## Packages

The code follows decision 11 (`docs/decisions/`): a shared domain is an engine, and a command
is a slice that uses engines through their ports and never another slice.

- An engine is `internal/engine/<name>/{domain,port,port/porttest,<adapter>}`.
- A slice is `internal/slices/<cmd>/{command,domain,port,<adapter>}`.

The analyzer commands use the checking engine.

- `internal/rules/<name>` is a rule: a `go/analysis` pass over syntax, importing the standard
  library and the analysis framework and nothing of ours (`rule`, `rule-tests`). Rule fixtures
  are packages under `testdata/src`, one that must be caught and one that must be left.
  The graph check lets only an adapter import a rule, and `cmd` assemble one.
- `internal/engine/checking/port` declares the shared `Checker`, `Finding` and the sealed failures
  `Failed` and `Cancelled`. Its `porttest` holds the fake and the contract suite for the adapters.
- `internal/slices/comments/loader` loads the patterns with go list through `go/packages` and
  runs a syntax rule over each package's original files, tests included, reporting each finding
  once. The CLI assembly uses this loader for both `comments` and `funclen`.
- `command` is the command: `Patterns` is the checked argument (no empty or NUL pattern, none a flag
  or a loader query), `Run` prints each finding as `path:line:col: comments: <reason>` and exits 0,
  since the rule only reports, and `Classify` gives the failures their problems.

The `recursion` slice uses the checker port through the typed analyzer adapter at
`internal/engine/checking/loader`, which requests type information through `go/packages`.
The `internal/rules/recursion` analyzer reports named functions and methods in cycles of up to
three statically resolved calls within a package.

The `clockpoll` analyzer, bound through the same typed adapter, reports in `_test.go` files a `for`
loop whose condition calls `time.Now`, `time.Since` or `time.Until`, and a loop without an
initializer or post statement that selects on `time.After`, directly or through a variable set
from it. It reports each loop once.

The `conditions` analyzer reports an `if` or `for` condition with more than two `&&` or `||`
operators. The CLI assembly binds it to the checker port using the same syntax adapter as
`comments`. Its must-catch and must-leave fixtures run through the CLI.

`anti-slop funclen` reports a function, method or function literal with more than 70 physical
lines between its body braces. The brace lines of the body are outside the count. Generated
files are skipped. The command prints `path:line:col: funclen: <reason>` and exits 0 on findings.

In `_test.go` files, the rule recognizes case literals written directly in a range
expression, as in `for _, tc := range []testCase{…}`. It also recognizes
`cases := []testCase{…}` immediately followed in the same statement list by
`for _, tc := range cases`, including when the range has a label. An adjacent
block, `if` branch or `for` body can begin with that range, as can the callback
of an adjacent `t.Run` call. The `if` and `for` headers in this pattern have no
initializer, and the callback keeps the outer table name in scope.

An `if` without an initializer immediately before the range can also supply the
table. A branch qualifies when its sole statement assigns the literal to the
ranged variable, as in `cases = []testCase{…}`. Both branches can qualify.

Literal lines count when the range uses an alias or a slice expression such as
`cases[:]` or `cases[1:]`. They also count when matching the table to the range
would require following assignments through a loop, including when an early
`break` could preserve the table for a later range.

Only the physical lines spanned by case elements inside the literal's brace
lines are exempt. The literal's brace lines, blank lines and comments between
elements, setup, labels, loop and assertions all count.

For a multiline `cases := []testCase{…}` followed immediately by a three-line range
over `cases` with one assertion, the two literal brace lines and the three loop
lines give five counted lines. Add 65 setup lines and the body passes at 70.
Add one more setup line and the rule reports 71.

`anti-slop suppressions` reports a `//nolint:depguard` comment, or a `//nolint` that names
no linter or `all`, in the syntax adapter `comments` uses. It prints `path:line:col: suppressions: <reason>`
and exits 0 on findings. The generated plugin registers it for a project with a `go.mod`.

Around them:

- `internal/cli` is the UI every slice shares. It imports nothing of the project's: it turns
  the problems of the classifiers `cmd` hands it into the exit code, by `Precedence`, and prints
  the plain or JSON answer (decision 13). It builds on the kong fork (decision 12), tells a bad
  flag from an unknown command by the fork's typed parse errors, and stops a command on Ctrl-C
  (decision 8).
- `cmd/anti-slop` assembles everything: it makes the context, feeds the interrupts to
  `internal/cli` and passes each slice its checker and context.
- `internal/version` says what the build is.

Commands share the checking engine through its port. A context carries cancellation and
deadlines only, always as the first parameter and never in a struct or as a value.

The rules are taken from itos-container's `.golangci.yml`, and are default-deny: Go code under
`internal` that no role names is refused.

- `unclassified` refuses a package under `internal` or `pkg` that is not a role below, so a new
  package needs its role before lint accepts it.
- `domain` and `port` import only the standard library packages their exact lists name and the
  engines' and slices' packages; `domain-tests` and `port-tests` add the rest of the standard
  library, and the domain's tests rapid.
- `store-ports-io` and `command-io`: a port and a command do no I/O, neither `os`, `net` nor
  `syscall`. Their tests may read fixtures.
- `command`: a command imports the standard library, kong, `internal/cli`, and engines and
  slices; the graph check keeps it from another slice.
- `adapter`: an adapter imports its owner's port and domain and other engines' APIs, no other
  package of ours. Its tests may use `porttest`.
- `porttest`: the fakes import the standard library and engines only.
- `ui` and `version`: `internal/cli` imports the standard library and kong, and
  `internal/version` the standard library.
- `mocks`: no mocking library anywhere. Fakes live in `porttest`.
- `rapid`: the property library only in a domain's own tests.
- `kong`: kong only in `cmd`, `internal/cli` and a slice's `command` package.
- forbidigo, taken from itos-template: `runtime.GOOS` is read only where an edge hands the OS in
  as a value, nothing prints with `fmt.Print*`, `print` or `println` outside the writers the UI
  hands down, `os.Exit`, `syscall.Exit` and `log.Fatal*` are for cmd alone, and nothing panics.
  Tests may ask the OS, exit and panic; `tools/` holds programs that print and exit.
- nolintlint: each `//nolint` names its linter and says why, and one that silences nothing is
  reported.
- gochecksumtype: see below.

go-arch-lint checks the owner arrows that the import prefixes of depguard cannot express, from
the roles declared in `anti-slop.yaml`: a slice's packages import no other slice's, and a
package no slice owns imports no slice. `anti-slop init` writes `.anti-slop/go-arch-lint.yml`
from the roles, so edit the roles and run init, never that file. The `suppressions` analyzer
refuses a `//nolint` of depguard.

### Adding a package

A package under `internal/engine/<name>/` or `internal/slices/<cmd>/` has the role its folder
names, `domain`, `port`, `port/porttest`, `command` or an adapter, and no other folder is
accepted until the rules name it. Lint or the check refusing an import after you add one means
the package is in the wrong role; move it, never loosen a rule.

- A command: add its slice as `internal/slices/<command>/command`, using engines through their
  ports. Add it to `cmd`'s bindings and give it scenarios.
- A new engine needs no edit to the depguard rules, and the `anti-slop.yaml` globs
  (`internal/engine/*/domain/**`, `internal/engine/*/port/**`, `internal/engine/**`) already
  name it, so `mise run coverage` holds it to 80% from then on.
- A new adapter is a folder beside `domain` and `port`; it imports its owner's port.
- A new slice is declared in `anti-slop.yaml` (`anti-slop init --roles slices:<name>=internal/slices/<name>/**`),
  and a second `anti-slop init` writes its import rules and its coverage floor.

A new sealed failure set, an interface with an unexported marker method like
`port.CheckFailure`, is annotated `//sumtype:decl` and given its problems, with their codes, in one
switch in its slice's classifier that names every kind. gochecksumtype then refuses the switch when a kind is
added and left out; without the annotation nothing checks it.

Code that differs by OS takes the OS as a value. Logic never branches on `runtime.GOOS`. A
build-tagged file holds only a call that one OS lacks, with no mutation site.

## Secure by design: where each input is checked

Every input from outside is checked where it enters, at the outer layer that meets it, into a
checked value: a type with unexported fields and one constructor that checks it, so holding one
proves it was checked. The layers inside trust it and never check it again. Bad input is refused
with a problem naming it, never repaired; only a lossless normalization is allowed. Everything is
under `internal/`, which no other module can import, so nothing outside reaches an inner layer.

| Edge                  | Input                                   | Checked value                                  | Where it is checked                                                                                  |
| --------------------- | --------------------------------------- | ---------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| Command line          | `comments`' package arguments           | `command.Patterns` (go list patterns)          | `command.NewPatterns`, called by `Run`; none given, an empty one, one with a NUL byte, one starting with `-` or of the form `name=value` is `comments.pattern-invalid` |
| Command line          | `--json` and `--no-json`                | kong's bool, in the command's `CLI`          | `internal/cli`'s `Flags` mappers and hook: a value, or a second giving, is `flags.switch-value` or `flags.repeated` |
| Command line          | an unknown flag or command              | none: refused                                  | kong's parse, told by its typed errors in `internal/cli`'s `ParseProblem`: `flags.unknown`, `command.unknown` |
| Command line          | `completion`'s shell                    | kong's enum                                    | kong's `enum` tag, refused as a usage failure                                                        |
| Environment           | `ANTI_SLOP_JSON`                 | the same bool as `--json`                      | kong's `env` tag, through the same mappers; the variable is not the flag, so it is never given twice |
| Build                 | the version and commit stamped by the linker | strings                                   | `internal/version`, which only prints them; none is parsed                                           |

## Tests

The checker port's contract suite runs against its fake and adapters. The scenarios in
`features/` run through two drivers (decision 14). The in-process driver calls `cmd`'s
`run` with buffers and the fake checker. CI sets `ANTI_SLOP_FEATURES_BINARY_DRIVER=1` to run the
built binary as well. Scenarios that load Go packages or read the stamped version carry
`@binary-only`. The tests in `internal/cli` exercise interrupt handling with fake signals.

A push judges and a nightly explores (decision 15). On a push, Linux runs every test and the
architecture check's fixtures and the scenarios under both drivers (the test job runs the binary
driver), and macOS and Windows run the tests of `cmd` and `internal` and the scenarios in process,
with each platform's paths, shell and line endings.

`.github/workflows/nightly.yml` runs once a day and by hand. Nothing waits on it.

- `platform`: every test, the import rules (go-arch-lint, through mise) and the scenarios through the binary
  driver on Linux, macOS and Windows, Windows's scenarios in two shards (`-shard=i/n`), each
  `go test -json` kept for the report.
- `explore`, on Linux, every step run whatever an earlier one said: the race detector;
  `tools/bin/nightly-fuzz`, each `Fuzz` target for a minute, which stays until itos-cc runs every
  fuzz target for a bounded time (donvargax/itos-cc#97); `mise run properties`, the
  tests of `cmd` and `internal` at a thousand checks (rapid reads `RAPID_CHECKS` and `RAPID_SEED`
  itself and prints the failing seed); `mise run coverage`, which holds each package under a floor
  in `itos-cc.yaml` to 80% of its statements, unit tests and scenarios (`coverage.scenario_command`)
  merged by statement. Each run's `go test -json` goes through `itos-cc tests report`.
- `mutation`, on Linux, sharded: one job per path group (`cmd` with `internal/cli`, `engine`
  and `version`; `internal/rules`; `internal/slices`), each running
  `itos-cc mutation run --all-tests --report-only <paths>` with its own 360-minute limit and its
  own artifact. The whole of `cmd` and `internal` does not fit one job. A first step fails if the
  groups leave a package out. `--all-tests` because `cmd` is reached only through the scenarios;
  survivors are reported, not failed.
- `report` keeps one open issue per branch, "Nightly red on <branch>", under the label
  `nightly-red`: the first red night opens it, each red night after comments on it, naming each
  red job, its failed steps and its failing tests from `go test -json`
  (`itos-cc tests report --nightly-red`), and a green night closes it.

A failure the nightly finds is fixed by a regression test, or by committing the fuzz input or the
property's fail file it printed, which every push then replays.

GitHub schedules a workflow from the default branch only. A project whose default branch has the
code gets the nightly from its `schedule`.

### Reporting test calls with golangci-lint

Save this standalone golangci-lint v2 configuration as `test-calls.yml` and run
`golangci-lint run --config test-calls.yml ./...`. Findings are printed and leave
the exit status at 0. The command runs without automatic fixes.
[Upstream linter settings](https://golangci-lint.run/docs/linters/configuration/)

```yaml
version: "2"
run:
  issues-exit-code: 0
linters:
  default: none
  enable:
    - forbidigo
    - usetesting
  settings:
    forbidigo:
      analyze-types: true
      forbid:
        - pattern: '^time\.Sleep$'
          msg: Avoid time.Sleep in tests.
        - pattern: '^os\.Unsetenv$'
          msg: Avoid os.Unsetenv in tests.
    usetesting:
      os-create-temp: false
      os-mkdir-temp: false
      os-setenv: true
      os-temp-dir: false
      os-chdir: false
      context-background: false
      context-todo: false
  exclusions:
    rules:
      - path-except: '_test\.go$'
        linters:
          - forbidigo
```

In `env_test.go`, the calls below produce three findings.

```go
package example

import (
    "os"
    "testing"
    "time"
)

func pause() {
    time.Sleep(time.Millisecond) // forbidigo reports time.Sleep.
}

func TestEnvironment(t *testing.T) {
    _ = os.Unsetenv("EXAMPLE_MODE")       // forbidigo reports os.Unsetenv.
    _ = os.Setenv("EXAMPLE_MODE", "test") // usetesting suggests t.Setenv.
}
```

`forbidigo` checks both identifiers anywhere in `_test.go` files, including
helpers such as `pause` that have no testing handle. The `os-setenv` check
looks for `os.Setenv` in tests where it can suggest a replacement such as
`t.Setenv("EXAMPLE_MODE", "test")`, which restores the previous value at cleanup.
A helper with no testing handle can still contain an unreported `os.Setenv` call.

In ordinary production code such as `retry.go`, a retry delay written as
`time.Sleep(backoff)` is outside the `forbidigo` file scope. Wall-clock polling
and flake masking are covered by separate proposals.

## Quality checks

CI's `static` and `test` jobs run these checks in order:

- `gofmt` over `cmd`, `internal` and `features`, `go build`, `go vet`, `go mod verify`
  against `go.sum`, and `go mod tidy -diff` so the module files match the code.
- golangci-lint: the standard linters plus depguard, forbidigo, nolintlint, gosec on non-test
  code, revive's file-length limit and gochecksumtype, which refuses a type switch over a sealed set that
  leaves a kind out, a default arm not counting.
- `mise run lint`: golangci-lint with the anti-slop analyzers, go-arch-lint, govulncheck and the
  prose checks, which reviewdog reports on the lines a change touches. It is the task `anti-slop
  init` wrote; the tools it runs are pinned in `mise.toml`, with their checksums in `mise.lock`.
  CI first sets the default branch (`git remote set-head origin --auto`) that the task compares
  with.
- `go-arch-lint check --arch-file .anti-slop/go-arch-lint.yml --project-path .`, through
  `mise exec`, which fails on an import the roles in `anti-slop.yaml` do not allow, where the
  lint task only reports it.
- `go tool actionlint`, which checks the workflows.
- `mise run notices`, which saves the licences of the dependencies to `third_party/licenses`.
- `mise run secrets`, a credential scan of the commits a push or pull request brings (the
  task's gitleaks run, narrowed with `--log-opts`).
- The unit tests of `cmd` and `internal` with `RAPID_CHECKS=1`, then the release helpers'
  tests, over example repositories.
- `mise run coverage`, which is `itos-cc coverage floors`: the unit tests and the scenarios
  through the binary (`coverage.scenario_command` in `itos-cc.yaml`) together hold each package
  of the declared roles and slices to 80% of its statements.
- The scenarios in process, with the unit tests, and through the binary,
  `go test ./features -count=1` with `ANTI_SLOP_FEATURES_BINARY_DRIVER=1`, which builds
  the binary Go's test cache cannot track; then `mise run scenario-list`, which lists the live
  scenarios with no itos (a task of this repository, in `.mise.toml`).
- `mise exec -- itos-cc mutation run --count 10 --since <base> --seed <base> --all-tests
  --fail-uncovered=lines --report-only cmd internal`, run fresh on each push. The base is the pull request's
  base or the push's before; a branch's first push has no base and runs the packages with no
  `--since` and no `--fail-uncovered`, seeded by the head. `--report-only` makes the step log a
  surviving mutant, or with a base a changed line no test reaches, and still succeed; a broken
  invocation or a failed analysis fails it.
  `--all-tests` is there because `cmd` is reached only through the scenarios. No mutation
  result is committed: `.metrics/` is ignored.

Tools are pinned:

- The Go toolchain is pinned in `go.mod`, and govulncheck is a `tool` dependency there.
- `mise.toml` pins golangci-lint, go-arch-lint, govulncheck, go-licenses, itos-cc, gitleaks,
  reviewdog and vale, with their checksums in `mise.lock`, as `anti-slop init` writes them;
  `.github/actions/mise` installs them in CI with `mise install --locked`.
- `mise.local.toml` pins the release's tools, svu, git-cliff and GoReleaser, with their
  checksums in `mise.local.lock`. Init owns `mise.toml` and `mise.lock` and refuses to replace a
  changed one, so a project's own pins live in this second pair, which mise reads beside the
  first and a later `anti-slop init` leaves alone. `.github/actions/mise` trusts and installs it, and `release.yml` and `ci.yml`
  run the tools as `mise exec -- <tool>`.
- `tools/bin/pinned` still fetches the nightly's tools at fixed versions and checks each against
  a pinned SHA-256.
- Workflow actions are pinned by digest.

`docs/upgrading.md` says how to move any of these pins.

## Setup

A new project needs no itos. `itos-template new` prints one setup step, the move of
`LICENSE.project` to `LICENSE`, which gives the project its license. From then on the workflow
runs the Go steps, the scenarios and the Linux, macOS and Windows tests on the project's own
`main`, and the release job after them, as `docs/CLI.md` describes.

The release job runs pinned tools and plain commands, with no itos. svu reads the commits'
Conventional Commit headers since the last `vX.Y.Z` tag: a breaking change makes a major release,
a minor one before 1.0 (`--v0`); a feat a minor one; a fix a patch; a range with none of them
cuts no release, and neither does a commit whose header is not a Conventional Commit. The job
refuses a version whose major does not match the module path of `go.mod`, since Go's module proxy
would refuse the tag. git-cliff writes the notes from `cliff.toml`: the commits grouped by type
and every `BREAKING-CHANGE` and `Upgrading` footer. The job verifies the attestation on the built
linux amd64 archive before it publishes, then asks proxy.golang.org for the version.

The release can publish a container image through `.goreleaser.yaml`'s `kos` section (decision
17). It is off; `disable: false` turns it on. ko builds the same static binary into an image with
no Dockerfile, on the distroless static nonroot base pinned by digest, which Renovate moves
through a regex manager over `.goreleaser.yaml`. The image is for linux/amd64 and linux/arm64, is
tagged with the version only and keeps ko's SBOM. When `dist/goreleaser/artifacts.json` lists an
image, `release.yml` attests its digest, then verifies it with `gh attestation verify
oci://<image>@<digest>` before it publishes; with none listed both steps say so and pass. The
release job holds `packages: write` for the push, and `ci.yml`'s static job runs
`mise exec -- goreleaser check` so the section stays valid while it is off.

The project starts with no mutation results and commits none. A branch's first push mutates the
whole packages, judging survivors only, and each later push the functions it changes; a surviving mutant is reported and is a test to write.
`itos-cc.yaml` holds the coverage floors and lists no mutation exceptions; one added later
carries a hash of the function's body, which refuses it once the function changes.
