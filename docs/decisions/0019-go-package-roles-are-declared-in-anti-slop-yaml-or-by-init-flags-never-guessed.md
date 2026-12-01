# Go package roles are declared in anti-slop.yaml or by init flags, never guessed

Issue [#31](https://github.com/donvargaxdev/anti-slop/issues/31), part of
[#29](https://github.com/donvargaxdev/anti-slop/issues/29), defines the role input
the layer and coverage checks will read: which Go package directories are `domain`,
`adapters`, `slices` or `cmd`, and which slice owns each. No check is part of this
decision.

A role is only what the project declares. `anti-slop init --roles role=glob[,glob...]`
(and `slices:name=glob` for the packages a slice owns) writes the declaration to
`anti-slop.yaml` in the project root, and the file can be written or edited by hand
to the same effect. Init detects only the language, from the source files, the
module path, from `go.mod`, and the tool configuration it already writes. A
directory called `domain` is not a domain. Until a role or a slice is declared,
the role-based rules only report.

The file follows `docs/CONFIG.md`: YAML read as JSON's data model, a `version`,
snake case keys, lists of named objects, unknown keys refused, every problem named
by its key's path. Globs are directories from the project root with `*`, `?` and
a whole `**` segment, written with `/`. A package has the first listed role that
names it, and the first slice that names it owns it. A flag replaces the globs of
the role or slice it names and leaves the others as they are, so a second init keeps
what it was not asked to change. An unchanged configuration is not rewritten, so
the author's comments stay.

The configuration is an engine, `internal/engine/roles`, so the checks that read it
are slices that use its domain and port without importing init.

## Upstream tools considered

- [golangci-lint's depguard](https://golangci-lint.run/usage/linters/#depguard) takes
  file globs per rule, but they select the files a rule judges and give no role or owner
  to a package for other checks to read.
- [go-arch-lint](https://github.com/fe3dback/go-arch-lint) declares components with
  `in` globs and their allowed dependencies in its own file, and checks the imports. It is
  a layer check, not an input a coverage check can share, and it would add a second
  configuration file and tool to the project.
- [Doublestar](https://github.com/bmatcuk/doublestar) matches `**` globs. Adding it
  as a direct dependency is not needed for the small glob subset the roles use.

## Why they do not fit

None gives the project's own checks a declared role and slice per package that they
share, and this item must add no tool or dependency. The roles engine holds that
input with the standard library and the YAML library the project already uses.
