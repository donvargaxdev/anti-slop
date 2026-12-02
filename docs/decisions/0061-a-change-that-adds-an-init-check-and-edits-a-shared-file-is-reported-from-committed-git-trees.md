# A change that adds an init check and edits a shared file is reported from committed Git trees

Issue [#61](https://github.com/donvargaxdev/anti-slop/issues/61) follows
[#52](https://github.com/donvargaxdev/anti-slop/issues/52), which settled that adding a check to init touches
no shared file. Nothing enforced it, and the next check edited the init port, the domain's hook list,
`MAP.md` and `docs/init.md`. A decision that is not enforced regresses.

Three things now hold it. The registry carries every extension point a check has, including its commands in
the Git hooks and its file in `docs/init-checks`. Tests in `internal/slices/init` freeze the content of the
shared files (decision made 2026-12-01: adding a check touches no shared file; the rejected alternative is
a per-check list in a shared file, which made every two init changes conflict). And `tools/bin/shared-files`
reports, on the pull request, a change that adds a check and edits one of those files.

The report compares a base commit with `HEAD` by their committed trees, as
[decision 18](0018-new-tool-decisions-are-checked-against-committed-git-trees.md) does for new tools, so
nothing of the working tree is read. A change adds a check when it adds a file to `docs/init-checks` other
than its README, or a Go source to `internal/slices/init/project` that calls `register(check{`. For each of
the four shared files such a change edits, it prints one `path: shared-files: message` line, which
Reviewdog reads with the same errorformat as the `new-tools` runner. It is warn-only and exits 0 whatever it
finds.

## Upstream tools considered

- [`apidiff`](https://pkg.go.dev/golang.org/x/exp/cmd/apidiff) reports a Go package's API change between two
  versions.
- [Danger](https://danger.systems/) (danger-js, danger-go) runs rules over a pull request's modified files.
- [GitHub CODEOWNERS](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-code-owners)
  routes the review of a path.
- [go-arch-lint](https://github.com/fe3dback/go-arch-lint) and
  [depguard](https://github.com/OpenPeeDeeP/depguard) govern Go imports.
- [Decision 18's `anti-slop new-tools`](0018-new-tool-decisions-are-checked-against-committed-git-trees.md)
  compares committed Git trees for added programs.

## Why they do not fit

`apidiff` counts an addition as compatible, so it cannot say that a package's surface is closed, and it does
not read docs. Danger needs a Dangerfile script and CI token handling, init's rule is no scripts, and it is not
pinned through mise here. CODEOWNERS asks for a review and neither fails nor reports the pattern. The import
checks govern which package imports which, not which files or identifiers a change adds. None reports that a
new check edited a shared file. The report reuses decision 18's tree comparison with the Go standard library
and Git, and lives in `tools/bin` because its paths are this repository's own, not a rule for a project init
configures.
