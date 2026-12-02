# Upgrading

## Removal of `anti-slop count`

Replace `anti-slop count` calls in scripts with a line and word counter. If you consumed
`count --json`, update the script to read the replacement's output. Choose a counter that
includes a final line without a newline if your inputs need that behavior.

## Import rules for a Go module

For a project with a `go.mod`, `anti-slop init` now writes more: the pinned go-arch-lint in
`mise.toml` and `mise.lock`, its runner in `.reviewdog.yml`, and the `suppressions` rule in the
plugin under `.anti-slop/go/`. Init refuses to replace a generated file whose contents differ,
so to take these, delete the generated files of the earlier init and run it again, then run
`mise install --locked`. Read `docs/init.md` for the roles that turn the rules on.

## Coverage floors for a Go module

For a project with a `go.mod`, `anti-slop init` now also writes `.testcoverage.yml`, `.anti-slop/coverage.sh`,
a `coverage` task and the pinned go-test-coverage in `mise.toml` and `mise.lock`. Init refuses to replace
a generated file whose contents differ, so to take them, delete the generated `mise.toml` and `mise.lock`
of the earlier init and run it again, then run `mise install --locked`. An existing `.testcoverage.yml` is
merged, never replaced. Read `docs/init.md` for the roles that turn the floors on.

## Vulnerability check for a Go module

For a project with a `go.mod`, `anti-slop init` now also writes `.anti-slop/govulncheck.sh`, a `govulncheck`
runner in `.reviewdog.yml` and the pinned govulncheck in `mise.toml` and `mise.lock`. Init refuses to replace a
generated file whose contents differ, so to take them, delete the generated `mise.toml`, `mise.lock` and
`.reviewdog.yml` of the earlier init and run it again, then run `mise install --locked`. The lint task now needs
the network to read the vulnerability database. Read `docs/init.md` for the toolchain it uses.

## Licence notices for a Go module

For a project with a `go.mod`, `anti-slop init` now also writes `.anti-slop/notices.sh`, a `notices` task in
`mise.toml` and the pinned go-licenses in `mise.toml` and `mise.lock`. Init refuses to replace a generated file
whose contents differ, so to take them, delete the generated `mise.toml` and `mise.lock` of the earlier init
and run it again, then run `mise install --locked`. `mise run notices` writes `THIRD_PARTY_NOTICES.md`
between two marker lines and keeps what is outside them. Read `docs/init.md` for what it needs.

## Repository tools and releases

Read the current branch's configuration and tool comments before moving a pin. Preserve verified
checksums when upgrading the tools fetched by `tools/bin/pinned`; never update only a version
beside stale hashes.

Go dependencies are locked in go.mod/go.sum. Use the project's gates to check module
verification and tidy-diff, and review code and vulnerability results before an update lands.
The Go toolchain is pinned too: its standard library is part of the resulting code, so security
patches matter even when module versions stay unchanged.

Tools by itos's owner can be pinned on release. Other updates normally wait seven days, with
security fixes following the existing security-update policy. A Go release moves go.mod's
toolchain line as soon as CI passes on its pull request, since its standard library carries
security patches. Renovate reads `.github/renovate.json5` from `main`, so its requests follow
that file's managers, land through rebased pull requests and are judged by the project's own CI.

Renovate also tracks the versions pinned in `tools/bin/pinned`, from the `# renovate: depName=`
line above each `version=`. It cannot read a release's checksums, so a bumped version beside the
old checksums fails the pull request's CI and never lands. To land it, check out the pull
request's branch, refresh that tool's checksums and asset ID from the release, commit them there
and push. CI then runs again on the same pull request.

The committed file alone does not make Renovate run: install the Renovate App on the repository
and see a pull request open before counting on it. The file cannot prove the App is installed.

Mutation runs fresh in CI on each push, so a move of itos-cc needs no records renewed.

git-cliff publishes a `.sha512` file per archive rather than a checksums file: move its pin by
checking each archive against that file first, then pinning the archive's SHA-256.

The release job in `ci.yml` runs only on a push to `main`, after the ci and platform jobs pass,
and cuts a release when the commits since the last tag call for one: GoReleaser's five archives
and `checksums.txt`, the archives attested, published with the notes `tools/bin/release-notes`
writes.
