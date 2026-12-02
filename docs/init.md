# Initialize linting

Run `anti-slop init` in the project root. It detects Go, TypeScript and prose by file extension,
ignoring case, and configures every stack present. It skips Git internals, vendored dependencies,
and its own output directories. It accepts already generated files with identical content and
refuses to replace a file with different content, except the Git hooks and golangci-lint files,
which it merges into. Projects without a supported file exit 82.

| Stack | Native configuration |
| --- | --- |
| Go | `.golangci.yml`, `.custom-gcl.yml`, and the analyzer source and module checksums under `.anti-slop/go/`; with a `go.mod`, `.anti-slop/go-arch-lint.yml` and the `coverage` and `notices` tasks in `mise.toml` |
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

## An existing golangci-lint configuration

A project's own `.golangci.yml` is merged into, never refused, so long as it is a golangci-lint v2
file (`version: "2"`) that parses. Init refuses, exit 82, a file that is not v2 or cannot be parsed,
and the message says what to change. `.custom-gcl.yml` is merged the same way.

- **Added:** the `anti-slop` custom linter, each of `anti-slop`, `forbidigo`, `funlen`, `nolintlint`
  and `usetesting` that `linters.enable` lacks, init's `forbidigo` pattern and its exclusion rules
  that the project does not already hold, init's `issues` limits, and the settings of a linter the
  project has no settings for.
- **Kept:** `linters.default` (init never sets it: golangci-lint's default is `standard`), the project's
  other linters, settings, exclusions and comments. Where the project sets a value init would set
  differently, such as `default: standard` or another `funlen.lines`, the project's value stays and
  init prints a line on standard error saying so. Init adds no key to the settings of `funlen`,
  `nolintlint` or `usetesting` that the project already has.
- **Ownership:** each entry init adds has a comment above it that names anti-slop init. A later init
  updates those entries in place and drops one it no longer wants, and a second init changes nothing.
  Delete the comment line to make an entry yours.
- **Formatting:** the file is read and written with `go.yaml.in/yaml/v3` nodes, which keep comments
  and the order of keys and lists. They do not keep blank lines, and the first merge writes lists
  indented by two. A file that needs no entry is not rewritten.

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

## Coverage report

A project with a `go.mod` also gets a `coverage` task in `mise.toml`, whatever roles it declares. It is one
line, `go test -cover ./...`, so it prints each package's statement coverage and fails only when a test
fails. It holds no floor and merges no scenario coverage: a package below 80% is printed and the task
still passes. Per-package floors wait for a command in itos-cc
(donvargax/itos-cc#92), which init will then call. The
roles in `anti-slop.yaml` stay, since the import rules read them. A project without a `go.mod` gets no
task.

```sh
mise run coverage
```

## Vulnerability check

A project with a `go.mod` also gets a vulnerability check (decision 22), whatever roles it declares. Init
writes a `govulncheck` runner in `.reviewdog.yml`, so `mise run lint` reports each known vulnerability the
code reaches, at the call that reaches it, like the other findings. The runner's command line is
`govulncheck ./...`, and Reviewdog reads govulncheck's own report:

```text
      #1: main.go:5:29: app.main calls vuln.Parse
```

[govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) exits 3 when it finds a vulnerability,
which is a finding and not a failure, so the runner accepts that exit and any other fails the task. Init sets
no toolchain: Go's default `GOTOOLCHAIN=auto` switches up to the `toolchain` line of `go.mod` when the
local Go is older, and a newer local Go is used as it is.

govulncheck has no release binaries, so mise builds it from its module with the `go` backend. It is pinned in
`mise.toml` and `mise.lock` to an exact version. Go's checksum database verifies the modules that backend
builds with, so init adds no check of the installed binary. A project without a `go.mod` gets none of this.
The scan reads the vulnerability database over the network, so it needs `vuln.go.dev`. Run it at push time by
Git's own configuration hooks (Git 2.54 or later):
`git config set hook.anti-slop-vulncheck.event pre-push` and
`git config set hook.anti-slop-vulncheck.command 'mise exec -- govulncheck ./...'`.

## Licence notices

A project with a `go.mod` also gets a `notices` task in `mise.toml`, whatever roles it declares. It runs the
pinned [go-licenses](https://github.com/google/go-licenses) directly, with the module path init read from
`go.mod`:

```text
go-licenses save ./... --save_path third_party/licenses --force --ignore example.invalid/m
```

`mise run notices` saves the licence text, attribution and any source a licence requires of each dependency
to `third_party/licenses`. That folder is the notices: go-licenses keeps the upstream text, and a second run
gives the same folder. Init does not merge it into `THIRD_PARTY_NOTICES.md` or any other file the project
writes, so existing attribution stays as it is, and it writes no script under `.anti-slop/`.

go-licenses has no release binaries, so mise builds it from its module with the `go` backend. It is pinned in
`mise.toml` and `mise.lock` to an exact version, and the checksum go.sum holds for that module is written
beside it. Go's checksum database verifies the module mise builds, so init adds no check of its own. A
`go.mod` whose module path holds a character a module path may not, such as a space or a quote, gets no task,
because the path goes into a shell command. A project without a `go.mod` gets none of this, and init still
succeeds.

## Secret scanning

Every project gets secret scanning with [gitleaks](https://github.com/gitleaks/gitleaks) (MIT), whether or not
it has a `go.mod`. It guards credentials a person or a coding agent can commit by accident: API keys, model
subscription tokens and cloud keys. A token that is pushed is copied within minutes, so the check fails before
the merge, in CI, and before the commit, in the hook.

Init writes a `secrets` task in `mise.toml`, one line, which scans every commit with the pinned gitleaks and
redacts what it finds:

```text
gitleaks git --redact --verbose --no-banner --no-color
```

A finding names its rule, file and line, and never prints the secret. gitleaks is pinned in `mise.toml` and
`mise.lock` to an exact version with the checksum of each release archive, which `mise install --locked`
verifies. Init also adds the scan of the staged changes to the `anti-slop-pre-commit` hook (see Git hooks),
after the Go formatter, so the scan reads what the commit will hold. Staging a secret refuses the commit.
`git commit --no-verify` skips the hook, so the task in CI is the check that stays.

Init writes no gitleaks configuration. gitleaks reads a `.gitleaks.toml` in the project's root, so one you have
is used as it is and a later init leaves it alone. To keep gitleaks's own rules beside yours, put
`[extend]` with `useDefault = true` in it. Init writes no script under `.anti-slop/`.

Run the scan in CI on each pull request and push by calling the task. The checkout needs the whole history,
since the task scans every commit, and a pull request can scan the commits it brings with a range:
`mise exec -- gitleaks git --redact --verbose --log-opts="origin/main..HEAD"`.

```yaml
- uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
  with:
    fetch-depth: 0
- run: mise install --locked
- run: mise run secrets
```

The first run reports secrets committed before the project adopted the scan. Init rewrites no history: revoke
each credential it finds, which is the response to a leak, and then record the finding in a
`.gitleaksignore` file or an allowlist in `.gitleaks.toml`. gitleaks does not know every format, and the scan
finds nothing it has no rule for.

GitHub push protection, where it is available, complements the check but does not replace it. It covers only
public repositories, unless the organization pays for Advanced Security, and only the token formats of GitHub's
partners, at the time of the push to GitHub. gitleaks also covers private repositories, other hosts and custom
patterns.

## Git hooks

Every project gets Git's own configuration hooks (Git 2.54 or later), written to
`.anti-slop/hooks.gitconfig`, a file you track, and included once by the local Git configuration
(`git config --local --get-all include.path`). The hooks are named `anti-slop-pre-commit` and
`anti-slop-pre-push`, and the file and the two events are the same whether or not the project has a
`go.mod`. Each detected language adds its own commands to them, and every project gets the secret scan
before a commit; an event that has no command runs `:` and passes. Check them with `git hook list pre-commit`.

| Language | Event | Command |
| --- | --- | --- |
| Go, with a `go.mod` | pre-commit | gofmt on each staged Go file, which is staged again once formatted |
| Every project | pre-commit | `mise exec -- gitleaks git --staged --redact`, after gofmt; a finding refuses the commit |
| Go, with a `go.mod` | pre-push | `go vet ./...`; a diagnostic stops the push |

A staged Go file that also has changes you have not staged is not staged whole: the commit is refused
while that file is not formatted, so run `gofmt -w` on it. A file you have not staged is never read or
changed. Init adds no script. gofmt and `go vet` come with Go; gitleaks is pinned in `mise.toml` (see Secret scanning).

Init rewrites only the two hooks it names, in place, and keeps every other hook, setting and comment in the file,
and the other hooks and `include.path` entries of your Git configuration. It adds the include only in the
top directory of a Git work tree; elsewhere it writes the file and a later init, run in the repository, includes
it. In a linked work tree the include goes in that work tree's own configuration, so pruning it leaves the
others untouched. The include is local to a clone, so run init, or `git config --local --add include.path <path to the file>`,
in each new clone.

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

## New programs without a decision record

Every project gets a `new-tools` runner in `.reviewdog.yml`, with or without a `go.mod` (decision 18,
issue #55). It runs `anti-slop new-tools --base "$ANTI_SLOP_MERGE_BASE"`, and Reviewdog reads the
`path: new-tools: message` lines. The lint task exports `ANTI_SLOP_MERGE_BASE` as the merge base it already
gives Reviewdog's diff, so every linter judges the same change. The report is warn-only: the command exits 0
whatever it finds, so a finding never fails the lint task, the hook or CI. Adding a decision record that names
the upstream tools considered clears it; read the `new-tools` section of `docs/CLI.md`.

The runner needs anti-slop on the PATH, so init pins the version of the anti-slop that wrote the
configuration in `mise.toml` and `mise.lock`, built from its module with the `go` backend, which Go's checksum
database verifies. A binary that knows no version (a build from a checkout with no stamp) pins nothing and
writes no runner. Init writes the pin, the runner and the task's one extra line, and no script.
