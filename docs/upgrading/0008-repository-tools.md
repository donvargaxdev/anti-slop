# Repository tools and releases

Read the current branch's configuration and tool comments before moving a pin. Never update only a version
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

The committed file alone does not make Renovate run: install the Renovate App on the repository
and see a pull request open before counting on it. The file cannot prove the App is installed.

Mutation runs fresh in CI on each push, so a move of itos-cc needs no records renewed.


The release job in `ci.yml` runs only on a push to `main`, after the ci and platform jobs pass,
and cuts a release when the commits since the last tag call for one: GoReleaser's five archives
and `checksums.txt`, the archives attested, published with the notes git-cliff writes from
`cliff.toml`.
