# Import rules

- Start: `roles/domain/layers.go` (the policy), `init/project/layers.go` (go-arch-lint's file,
  its runner and its registration) and `features/init_layers_test.go`.
- Test: `go test ./features -run TestInitGoLayerRules` over the binary.
- Roles: the declaration, globs and merge are `internal/engine/roles/domain`; `anti-slop.yaml`
  is read and written by `internal/engine/roles/config` behind the port in `roles/port` (fake and
  contract in `port/porttest`); `features/init_roles_test.go` runs `TestInitDeclaredGoRoles`.

## Import rules for declared roles

A project with a `go.mod` also gets owner-scoped import rules (decision 20). Declare the roles with
`--roles` or in `anti-slop.yaml` (decision 19). Init writes `.anti-slop/go-arch-lint.yml`, a
[go-arch-lint](https://github.com/fe3dback/go-arch-lint) configuration with a component for each
slice and each unowned role. A package a slice owns may import its own slice's packages and
those no slice owns, and not another slice's. A `cmd` package may import any package, and a package
no role names is not judged. Edit the roles, not the file: the next init rewrites it, removes it
when the roles name no package, and refuses a file at that path it did not write. The file
excludes `third_party/licenses`, where the notices task copies the sources of dependencies, and init
lists no package under it.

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

## Code that differs by OS takes the OS as a value

The generated `.golangci.yml` also holds a `forbidigo` pattern, `^runtime\.GOOS$`, beside the one for
`time.Sleep`. It reports every read of `runtime.GOOS`, test files included. With `analyze-types: true`
a read through an import alias, or a copy compared later, is reported too. Code that differs by OS
takes the OS as a value, and only the edge that hands it in reads `runtime.GOOS`. Staticcheck's SA4032
catches only impossible comparisons, so it does not cover this.

A project allows its platform edge with an entry of its own under `linters.exclusions.rules`, which
init's merge keeps:

```yaml
linters:
  exclusions:
    rules:
      - path: ^internal/platform/
        linters: [forbidigo]
        text: runtime\.GOOS
```

A project that already forbids the same pattern in `linters.settings.forbidigo.forbid` keeps its own entry.
