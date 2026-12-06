# Initialize linting

Run `anti-slop init` in the project root. It detects Go, TypeScript and prose by file extension,
ignoring case, and configures every stack present. It skips Git internals, vendored dependencies,
and its own output directories. It accepts already generated files with identical content and
refuses to replace a file with different content, except the Git hooks and golangci-lint files,
which it merges into. Projects without a supported file exit 82.

| Stack | Native configuration |
| --- | --- |
| Go | `.golangci.yml`, `.custom-gcl.yml`, and the analyzer source and module checksums under `.anti-slop/go/` |
| TypeScript | `oxlintrc.json` extending the pinned landmines plugin |
| Prose | `.vale.ini` using the pinned ai-tells styles, and the rules and sections of the document caps |

Every project gets one `.reviewdog.yml`, `mise.toml`, `mise.lock`, and the Git hooks in
`.anti-slop/hooks.gitconfig`. Init writes no script under `.anti-slop/`. Each check init configures beyond the languages' own is described in a file of its
own in [`docs/init-checks/`](init-checks/README.md).
Go uses the same anti-slop analyzers as the executable, including the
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

## Local lint and pre-commit

Review the generated configuration and trust it in mise. Set the tracked default branch if
the checkout lacks `origin/HEAD`.

```sh
git remote set-head origin --auto
mise trust ./mise.toml
mise install --locked
mise run lint
```

Init also writes `.anti-slop/hooks.gitconfig` and includes it in the local Git configuration, so
Git (2.54 or later) runs the `anti-slop-pre-commit` and `anti-slop-pre-push` hooks it names. Check them
with `git hook list pre-commit`. [Git hooks](init-checks/git-hooks.md) says what each runs. Init
adds no hook that runs `mise run lint`; run the task yourself as above.

The task compares the working tree against the merge base of HEAD and the tracked default
branch. Reviewdog reports findings on changed lines and returns success for findings. Tool
and configuration failures can fail the task.

The task needs a POSIX `sh` on the PATH, which Git for Windows provides. Reviewdog runs its
runners with `cmd.exe` on Windows unless `SHELL` is set, so the task sets `SHELL` to that `sh`
before it runs Reviewdog. Linux and macOS are unchanged.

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
