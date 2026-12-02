# Initialize linting

Run `anti-slop init` in the project root. It detects Go, TypeScript and prose by file extension,
ignoring case, and configures every stack present. It skips Git internals, vendored dependencies,
and its own output directories. It accepts already generated files with identical content and
refuses to replace a file with different content. Projects without a supported file exit 82.

| Stack | Native configuration |
| --- | --- |
| Go | `.golangci.yml`, `.custom-gcl.yml`, and the analyzer source and module checksums under `.anti-slop/go/`; with a `go.mod`, `.anti-slop/go-arch-lint.yml`, `.testcoverage.yml`, `.anti-slop/coverage.sh`, `.anti-slop/govulncheck.sh` and `.anti-slop/notices.sh` |
| TypeScript | `oxlintrc.json` extending the pinned landmines plugin |
| Prose | `.vale.ini` using the pinned ai-tells styles |

Every project gets one `.reviewdog.yml`, `mise.toml`, `mise.lock`, and a generated pre-commit hook
under `.anti-slop/`. Go uses the same anti-slop analyzers as the executable, including the
test-table exemption in `funclen`. The upstream `funlen` rule applies its 70-line limit to
non-test files. Go module builds require Git and Go 1.27 or later on PATH.

Use mise 2026.10.22 or later. For TypeScript, initialization resolves the npm graph with
embedded aube and requires registry access. It enforces a seven-day minimum release age during
resolution and disables dependency build scripts. Commit the generated `.mise/locks/` sidecars
alongside `mise.lock`. When updating pins, use exact versions and regenerate the lock and
sidecars together.

```sh
AUBE_MINIMUM_RELEASE_AGE_STRICT=true mise lock
mise install --locked
```

Native archive checksums come from the pinned releases. The analyzer module's Go checksums
are in its generated `go.sum`. [Reviewdog](https://github.com/reviewdog/reviewdog/releases/tag/v0.21.0),
[golangci-lint](https://github.com/golangci/golangci-lint/releases/tag/v2.14.0),
[Vale](https://github.com/vale-cli/vale/releases/tag/v3.15.2),
[ai-tells](https://github.com/tbhb/vale-ai-tells/releases/tag/v1.37.0).

## Import rules for declared roles

A project with a `go.mod` also gets owner-scoped import rules (decision 20). Declare the roles with
`--roles` or in `anti-slop.yaml` (decision 19). Init writes `.anti-slop/go-arch-lint.yml`, a
[go-arch-lint](https://github.com/fe3dback/go-arch-lint) configuration with a component for each
slice and each unowned role. A package a slice owns may import its own slice's packages and
those no slice owns, and not another slice's. A `cmd` package may import any package, and a package
no role names is not judged. Edit the roles, not the file: the next init rewrites it, removes it
when the roles name no package, and refuses a file at that path it did not write.

```sh
anti-slop init --roles slices:billing=internal/billing/** --roles slices:shipping=internal/shipping
```

Until a role or a slice is declared there is no policy file. The lint task then prints that no
roles are declared, finds nothing and succeeds, and no owner is guessed from a path. The
task reports an import across owners on a changed line, naming both components, like the
other findings, and still succeeds. A project without a `go.mod` gets none of this.

go-arch-lint is pinned in `mise.toml` and `mise.lock` with the checksum of each archive from its
[release](https://github.com/fe3dback/go-arch-lint/releases/tag/v1.19.2). The generated golangci-lint
plugin also holds the `suppressions` rule, which reports a `//nolint:depguard` and a `//nolint`
that names no linter, the two comments that would hide an import from the check. Run it alone with
`anti-slop suppressions ./...`.

## Coverage floors for declared roles

A project with a `go.mod` also gets a coverage floor for each package of a declared role (decision 21),
from the same roles. Init merges the floors into `.testcoverage.yml`, the configuration of
[go-test-coverage](https://github.com/vladopajic/go-test-coverage), and adds the `coverage` task, which
runs `.anti-slop/coverage.sh`. A package with a role or a slice is held to 80% by itself, so a covered
package never hides another below its floor. A package no role names has no floor. Init marks the
overrides it writes with `# anti-slop init: <owner>`, keeps every other setting of an existing file, and
replaces only its own overrides when the roles change. Edit the roles, not those overrides. Init refuses a
file that is not one YAML mapping.

```sh
mise run coverage -- <scenario command>
```

The task runs the unit tests of each package with their own profile, then builds the main packages with
`go build -cover` into `$SCENARIO_BIN_DIR`, runs the scenario command with `GOCOVERDIR` set, and merges
the counters with `go tool covdata merge`, so a line only a scenario reaches counts. With no command
only the unit tests count. go-test-coverage rounds each figure to one decimal, so a package at 79.95%
passes the floor of 80, and a package with no statements is skipped. When no package of a declared role has
a statement the task passes and says there is no floor to hold. Each file of the root directory is a
package of its own for go-test-coverage, and a `.` glob names those files.

Until a role or a slice is declared the task only reports the figures. A project without a `go.mod`
gets none of this. The tool is pinned in `mise.toml` and `mise.lock` with the checksum of each
[release](https://github.com/vladopajic/go-test-coverage/releases/tag/v2.23.0) archive. The task is slow, so
run it from Git's own configuration hooks (Git 2.54 or later) before a push:
`git config set hook.anti-slop-coverage.event pre-push` and
`git config set hook.anti-slop-coverage.command 'mise run coverage'`.

## Vulnerability check

A project with a `go.mod` also gets a vulnerability check (decision 22), whatever roles it declares. Init
writes `.anti-slop/govulncheck.sh` and a `govulncheck` runner in `.reviewdog.yml`, so `mise run lint`
reports each known vulnerability the code reaches, at the call that reaches it, like the other findings:

```text
main.go:5:29: GO-2026-0001 Parse mishandles input in example.invalid/vuln (app.main calls vuln.Parse; found in example.invalid/vuln@v1.0.0, fixed in example.invalid/vuln@v1.0.1)
```

The script runs [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) over every package and
its tests with `GOTOOLCHAIN` set to the `toolchain` directive of `go.mod`, so the standard library it judges
is the one the module ships and a machine's own Go hides nothing. It prints the toolchain it ran with on
stderr (`govulncheck: Go toolchain go1.27.4`). A `go.mod` with no `toolchain` directive is judged with the
Go on the PATH. A vulnerability found is a finding, not a failure: the script exits 0 for it, and nonzero
when the scan could not run, such as with a toolchain that cannot be had. `GOVULNDB` names another
vulnerability database, which is how the black-box test reads a fixture rather than the network.

govulncheck has no release binaries, so mise builds it from its module with the `go` backend. It is pinned in
`mise.toml` and `mise.lock` to an exact version, and the checksum go.sum holds for that module is written
beside it. The script refuses a govulncheck whose build information does not name the pinned version and
checksum. A project without a `go.mod` gets none of this. The scan reads the vulnerability database over
the network, so it needs `vuln.go.dev`. Run it at push time by Git's own configuration hooks (Git 2.54 or later):
`git config set hook.anti-slop-vulncheck.event pre-push` and
`git config set hook.anti-slop-vulncheck.command 'mise exec -- sh .anti-slop/govulncheck.sh'`.

## Licence notices

A project with a `go.mod` also gets licence notices (decision 23), whatever roles it declares. Init writes
`.anti-slop/notices.sh` and a `notices` task in `mise.toml`. `mise run notices` asks the pinned
[go-licenses](https://github.com/google/go-licenses) to save the licence and notice files of every
dependency the module builds, and writes them to `THIRD_PARTY_NOTICES.md` (`NOTICES_FILE` names another
file) between two marker lines:

```text
<!-- anti-slop notices: begin. Written by anti-slop init; edit outside these markers. -->
...
<!-- anti-slop notices: end -->
```

Each dependency is a `##` heading with its module path, and each file go-licenses saved for it follows
verbatim, so the upstream licence text and its attribution are the upstream's own. Finding a licence is
go-licenses' work and the script adds none of its own. The module itself is left out. Everything outside the
markers stays as it is: a notices file that already holds attribution keeps all of it and gets the block after
it, and running the task again writes the same block. A file with an opening marker and no closing one, or
the reverse, is refused unchanged. go-licenses stops on a dependency whose licence it cannot place, so the
file is not written then. The script runs `go mod download` first, so it needs the module proxy.

go-licenses has no release binaries, so mise builds it from its module with the `go` backend. It is pinned in
`mise.toml` and `mise.lock` to an exact version, and the checksum go.sum holds for that module is written
beside it. The script refuses a go-licenses whose build information does not name the pinned version and
checksum. A project without a `go.mod` gets none of this. Run it before a push by Git's own configuration
hooks (Git 2.54 or later): `git config set hook.anti-slop-notices.event pre-push` and
`git config set hook.anti-slop-notices.command 'mise run notices'`.

## Local lint and pre-commit

Review the generated configuration and trust it in mise. Set the tracked default branch if
the checkout lacks `origin/HEAD`. If you already have a pre-commit hook, review it before using
mise's hook installer.

```sh
git remote set-head origin --auto
mise trust ./mise.toml
mise install --locked
mise run lint
mise generate git-pre-commit --write --task=lint
```

To use Git's own configuration hooks (Git 2.54 or later) instead, name the task there:
`git config set hook.anti-slop.event pre-commit` and
`git config set hook.anti-slop.command 'mise run lint'`.

The task compares the working tree against the merge base of HEAD and the tracked default
branch. Reviewdog reports findings on changed lines and returns success for findings. Tool
and configuration failures can fail the task.

## GitHub pull requests

In a pull request job, check out the proposed changes, review and trust the generated mise
configuration, then install the locked tools. Run Reviewdog with the same configuration and
give the job's Reviewdog token pull request comment access.

```sh
mise install --locked
mise exec -- reviewdog -conf .reviewdog.yml -reporter=github-pr-review
```

See the reporter setup for GitHub Actions. [Reviewdog GitHub PR reviews](https://github.com/reviewdog/reviewdog#reporter-github-pr-review--reportergithub-pr-review)

## Verify the executable fixtures

Run `sh tools/check-init-fixture.sh go` to check changed-line reporting against a local Git
repository and its tracked default branch. The `typescript` mode checks the generated lock
and its negative controls. The `mixed`, `prose`, and `interrupt` modes cover stack detection
and signal handling. The TypeScript lock check uses Python 3.11 or later. The interrupt
fixture runs on Unix.
