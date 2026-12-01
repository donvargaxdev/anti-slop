# Owner-scoped Go imports are checked by go-arch-lint from the declared roles

Issue [#32](https://github.com/donvargaxdev/anti-slop/issues/32), part of
[#29](https://github.com/donvargaxdev/anti-slop/issues/29), asks `anti-slop init` to
configure an import check over the roles decision 19 declares. A package that a slice
owns may import its own slice's packages and the packages no slice owns, not another
slice's. Init writes native configuration of an upstream tool and no check of its own.

Init plugs the rules in only for a project with a `go.mod`. Without one it writes none of
them and still succeeds. The roles come from `--roles` or `anti-slop.yaml`, as before;
init detects the language, the module path and the configuration it already writes, and
guesses no owner from a directory's name. Until a role or a slice names a package no
policy file is written, and the lint task only says so and exits 0.

The policy is `.anti-slop/go-arch-lint.yml`, whole and init's own: a component for each
slice and each unowned role, one for the packages no role names, and the components each
may import, listed by directory so no glob can reach a neighbour. A second init rewrites
it when the roles change and removes it when they no longer name a package, but only while
it begins with init's header; a file someone else wrote is refused, and left alone when
there is no policy to write. The project's own `.go-arch-lint.yml` and `.golangci.yml`
are never touched. The lint task runs the check through the Reviewdog runner next to the
others, so a finding on a changed line is reported and the task still succeeds.

go-arch-lint is pinned in `mise.toml` and `mise.lock` to an exact version with the SHA-256
of each platform's archive, taken from the release's `checksums.txt`. The version is the
newest older than seven days when it was chosen, as the other pins are.

The comments that switch a rule off are the one thing the upstream tools cannot report.
The small `suppressions` analyzer reports a `//nolint:depguard` and a `//nolint` that names
no linter. It runs as `anti-slop suppressions` and, with the project's other analyzers,
in the generated golangci-lint plugin, which registers it only when there is a `go.mod`.

Hooks stay as init already writes them. A project that prefers Git's own configuration
hooks (`hook.<name>.event` and `hook.<name>.command`, Git 2.54 and later) can run
`mise run lint` from one; init writes none.

## Upstream tools considered

- [golangci-lint's depguard](https://golangci-lint.run/usage/linters/#depguard) takes an
  allow or deny list of import prefixes for the files a rule selects. It would put the
  policy in `.golangci.yml`, a file init refuses to replace and cannot merge into, and it
  names no owner: each slice would need a rule listing every other slice's packages.
- [go-arch-lint](https://github.com/fe3dback/go-arch-lint) declares components by
  directory and the components each may import, and reports the importing file and line
  with both components named. It is the only added tool.
- [golangci-lint's nolintlint](https://golangci-lint.run/usage/linters/#nolintlint)
  reports a `//nolint` without a linter or an explanation. It does not report a
  suppression that names depguard with an explanation, which is the one the policy forbids.
- [Revive](https://github.com/mgechev/revive) and [Staticcheck](https://staticcheck.dev)
  have no import-boundary rule for declared owners.

## Why they do not fit

Depguard has no notion of an owner, and go-arch-lint cannot say that a comment
silenced it. The import policy is go-arch-lint's configuration, generated from the roles
so it is never edited by hand. The comment that bypasses it is the small analyzer's.
