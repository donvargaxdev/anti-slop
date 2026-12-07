# Upgrading

## Git hooks do nothing in a checkout without the hooks file

Run `anti-slop init` again: each hook command in `.anti-slop/hooks.gitconfig` now starts with
`test -f .anti-slop/hooks.gitconfig || exit 0`, so a linked work tree on a branch without that file no longer
fails on the include of the main checkout. Commit the changed file.

## Headers on the files init writes

`anti-slop init` now starts each file it writes whole with a header, and a later init replaces a file
that still has it, so the next upgrade needs no deleting. Files an earlier init wrote have no header,
so init refuses them once: delete `.reviewdog.yml`, `.anti-slop/.gitignore`, `.anti-slop/reviewdog-caps.yml`
and the files under `.anti-slop/go/` and `.anti-slop/vale/`, keeping any you edited, run init again, and
review the diff. `oxlintrc.json` and the lock sidecars under `.mise/locks/` have no
header yet and are refused as before. [Initialize linting](init.md) says which files follow which header.

## Merging into mise.toml and mise.lock

`anti-slop init` now merges into `mise.toml` and `mise.lock` instead of writing them whole, so a project
can add its own tasks and pins to them. It marks each entry it writes with a comment that names
anti-slop init, and a later init updates those entries and keeps the rest. A `mise.toml` an earlier init
wrote has no marks, so init takes every entry in it for yours and leaves it as it is. To let init manage
the entries again, delete `mise.toml` and `mise.lock`, keeping any task or pin you added, run init again, and
add them back. A project that pins Node in `.node-version` no longer gets a `node` pin from init.
[Initialize linting](init.md#an-existing-mise-configuration) has the rules.

## No `.anti-slop/pre-commit` script

`anti-slop init` no longer writes `.anti-slop/pre-commit`. Nothing ran it: Git runs the hooks in
`.anti-slop/hooks.gitconfig`. Delete the file if an earlier init wrote it, and remove it from the
repository if you committed it.

## Removal of `anti-slop count`

Replace `anti-slop count` calls in scripts with a line and word counter. If you consumed
`count --json`, update the script to read the replacement's output. Choose a counter that
includes a final line without a newline if your inputs need that behavior.

## Import rules for a Go module

For a project with a `go.mod`, `anti-slop init` now writes more: the pinned go-arch-lint in
`mise.toml` and `mise.lock`, its runner in `.reviewdog.yml`, and the `suppressions` rule in the
plugin under `.anti-slop/go/`. Init refuses to replace a generated file whose contents differ,
so to take these, delete the generated files of the earlier init and run it again, then run
`mise install --locked`. Read `docs/init-checks/import-rules.md` for the roles that turn the rules on.

## Coverage floors and scripts removed

`anti-slop init` no longer writes `.anti-slop/coverage.sh`, `.anti-slop/govulncheck.sh`, `.testcoverage.yml`
or `.anti-slop/coverage-floors.txt`, and no longer pins go-test-coverage. For a project with a `go.mod` it
writes a one-line `coverage` task, `go test -cover ./...`, which prints each package's coverage and fails
only when a test fails, and a `govulncheck` runner of `govulncheck ./...`. Delete the four files from the
earlier init, and delete the generated `mise.toml`, `mise.lock` and `.reviewdog.yml` and run init again, then
run `mise install --locked`. Init sets no `GOTOOLCHAIN`: Go's default switches up to the `toolchain` line of
`go.mod`. The lint task still needs the network to read the vulnerability database. Read `docs/init-checks/known-vulnerabilities.md`.

## itos-cc 0.60.1 for repeated coverage runs

For a project with a `go.mod`, `anti-slop init` now pins `"github:donvargax/itos-cc" = "0.60.1"`, which drops the
forced `-count=1` from the Go coverage run, so repeated `mise run coverage` runs can use Go's test cache. The task
stays `itos-cc coverage floors`. Init refuses to replace a generated file whose contents differ, so delete the
generated `mise.toml` and `mise.lock` of the earlier init and run it again, then run `mise install --locked`.
Read `docs/init-checks/coverage.md`.

## Coverage floors from itos-cc

For a project with a `go.mod`, `anti-slop init` now pins `"github:donvargax/itos-cc" = "0.60.0"` in `mise.toml`
and `mise.lock`, and the `coverage` task is `itos-cc coverage floors` in place of `go test -cover ./...`. The task
holds each package of a declared role or slice to 80% in `itos-cc.yaml`, which init writes or merges into, keeping
your other settings such as `coverage.scenario_command`. Init refuses to replace a generated file whose contents
differ, so delete the generated `mise.toml` and `mise.lock` of the earlier init and run it again, then run
`mise install --locked`. Read `docs/init-checks/coverage.md`.

## Licence notices for a Go module

For a project with a `go.mod`, `anti-slop init` now also writes a `notices` task and the pinned go-licenses in
`mise.toml` and `mise.lock`. Init refuses to replace a generated file whose contents differ, so to take them,
delete the generated `mise.toml` and `mise.lock` of the earlier init and run it again, then run
`mise install --locked` and `mise run notices`. The task saves the dependencies' licences to
`third_party/licenses` and changes no other file. Read `docs/init-checks/licence-notices.md` for what it saves.

## Secret scanning for every project

`anti-slop init` now also pins gitleaks in `mise.toml` and `mise.lock`, writes a `secrets` task, and adds a
gitleaks scan of the staged changes to the `anti-slop-pre-commit` hook, with or without a `go.mod`. Init
refuses to replace a generated file whose contents differ, so to take them, delete the generated `mise.toml`,
`mise.lock` and `.anti-slop/hooks.gitconfig` of the earlier init and run it again (the next init also rewrites
the two hooks it owns in the hooks file), then run `mise install --locked`. Call `mise run secrets` in your CI
for each pull request and push; `docs/init-checks/secret-scanning.md` shows the step. A `.gitleaks.toml` you have is kept.

## Repository tools and releases

Read the current branch's configuration and tool comments before moving a pin. Preserve verified
checksums when upgrading the tools fetched by `tools/bin/pinned`; never update only a version
beside stale hashes. The tools init writes to `mise.toml` and `mise.lock` come from `anti-slop
init`: move them by upgrading anti-slop and running `anti-slop init` again. Init merges into both
files and keeps every entry it didn't write. The release's tools, svu, git-cliff and GoReleaser,
are such entries, without an init marker: move one by editing its version in `mise.toml` and
running `mise lock`, which refreshes `mise.lock`; commit both.

Go dependencies are locked in go.mod/go.sum. Use the project's gates to check module
verification and tidy-diff, and review code and vulnerability results before an update lands.
The Go toolchain is pinned too: its standard library is part of the resulting code, so security
patches matter even when module versions stay unchanged.

Tools by itos's owner can be pinned on release. Other updates normally wait seven days, with
security fixes following the existing security-update policy. A Go release moves go.mod's
toolchain line as soon as CI passes on its pull request, since its standard library carries
security patches. Renovate reads `.github/renovate.json5` from `main`, so its requests follow
that file's managers, land through rebased pull requests and are judged by the project's own CI.

Renovate also tracks the versions pinned in `tools/bin/pinned` (the nightly's tools), from the `# renovate: depName=`
line above each `version=`. It cannot read a release's checksums, so a bumped version beside the
old checksums fails the pull request's CI and never lands. To land it, check out the pull
request's branch, refresh that tool's checksums and asset ID from the release, commit them there
and push. CI then runs again on the same pull request.

The committed file alone does not make Renovate run: install the Renovate App on the repository
and see a pull request open before counting on it. The file cannot prove the App is installed.

Mutation runs fresh in CI on each push, so a move of itos-cc needs no records renewed.


The release job in `ci.yml` runs only on a push to `main`, after the ci and platform jobs pass,
and cuts a release when the commits since the last tag call for one: GoReleaser's five archives
and `checksums.txt`, the archives attested, published with the notes git-cliff writes from
`cliff.toml`.

## Git hooks

`anti-slop init` now also writes `.anti-slop/hooks.gitconfig` and adds it to the local Git configuration
as an `include.path`, in every project. Run init again in each clone and commit the file. It registers
`anti-slop-pre-commit` and `anti-slop-pre-push`; for a Go module the first runs gofmt on the staged Go files and
the second runs `go vet ./...`. Init keeps any other hook in the file and rewrites only those two names.

## New programs without a decision record

`anti-slop init` now also pins anti-slop in `mise.toml` and `mise.lock` and writes a `new-tools` runner in
`.reviewdog.yml` for every project, and the lint task exports `ANTI_SLOP_MERGE_BASE`. Init refuses to replace a
generated file whose contents differ, so to take them, delete the generated `mise.toml`, `mise.lock` and
`.reviewdog.yml` and run init again, then run `mise install --locked`. The report only warns. Read
`docs/init-checks/new-tools.md`.
