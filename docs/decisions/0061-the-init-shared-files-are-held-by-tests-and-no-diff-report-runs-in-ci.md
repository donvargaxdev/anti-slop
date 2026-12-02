# The init shared files are held by tests, and no diff report runs in CI

Issue [#61](https://github.com/donvargaxdev/anti-slop/issues/61) follows
[#52](https://github.com/donvargaxdev/anti-slop/issues/52), which settled that adding a check to init touches
no shared file. Nothing enforced it, and the next check edited the init port, the domain's hook list,
`MAP.md` and `docs/init.md`. A decision that is not enforced regresses.

Two things now hold it. The registry carries every extension point a check has, including its commands in
the Git hooks and its file in `docs/init-checks`. Tests in `internal/slices/init` freeze the content of the
shared files (decision made 2026-12-01: adding a check touches no shared file; the rejected alternative is
a per-check list in a shared file, which made every two init changes conflict).

## A report over the diff was tried and removed

A program in `tools/bin` that compared a base commit with `HEAD` by their committed Git trees, as
[decision 18](0018-new-tool-decisions-are-checked-against-committed-git-trees.md) does for new tools, and
warned when a change added a check and edited a shared file, was written for #61. Nothing ran it: this
repository's CI has no Reviewdog runner, and the review of the change refused an edit to the workflows to
add one. A report that no job runs is not an enforcement, so the program is removed. The tests above fail a
change that edits a shared file in a way a check would, which is the enforcement; a report over the diff
returns only with a job that runs it.

## Upstream tools considered

- [`apidiff`](https://pkg.go.dev/golang.org/x/exp/cmd/apidiff) reports a Go package's API change between two
  versions.
- [Danger](https://danger.systems/) (danger-js, danger-go) runs rules over a pull request's modified files.
- [GitHub CODEOWNERS](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-code-owners)
  routes the review of a path.
- [go-arch-lint](https://github.com/fe3dback/go-arch-lint) and
  [depguard](https://github.com/OpenPeeDeeP/depguard) govern Go imports.

## Why they do not fit

`apidiff` counts an addition as compatible, so it cannot say that a package's surface is closed, and it does
not read docs. Danger needs a Dangerfile script and CI token handling, init's rule is no scripts, and it is not
pinned through mise here. CODEOWNERS asks for a review and neither fails nor reports the pattern. The import
checks govern which package imports which, not which files or identifiers a change adds. The tests of the
shared files' content are the part of the rule that stays.
