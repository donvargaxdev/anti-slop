# Import rules

- Start: `roles/domain/layers.go` (the policy), `init/project/layers.go` (go-arch-lint's file,
  its runner and its registration) and `features/init_layers_test.go`. For TypeScript start in
  `roles/domain/boundaries.go` (the overrides) and `init/project/tsimports.go` (`oxlintrc.json`).
- Test: `go test ./features -run TestInitGoLayerRules` over the binary; `TestInitCoreFeatureRoles`
  holds the rules below against an itos-container-shaped fixture. For TypeScript, `go test ./features -run
  'TestInitTypeScript'` runs `TestInitTypeScriptRoles` and `TestInitTypeScriptImportRules`.
- Roles: the declaration, globs and merge are `internal/engine/roles/domain`; `anti-slop.yaml`
  is read and written by `internal/engine/roles/config` behind the port in `roles/port` (fake and
  contract in `port/porttest`); `features/init_roles_test.go` runs `TestInitDeclaredGoRoles`.

## The four roles

A project declares its roles once, in `anti-slop.yaml` or with `anti-slop init --roles`
(decision 19). The role names are the same in every language, and the folder names stay each
language's own.

| Role       | What it holds                                                            |
| ---------- | ------------------------------------------------------------------------ |
| `core`     | Shared rules and ports. No frameworks.                                   |
| `features` | One use case each. Declared once per feature, as `features:<name>`.      |
| `adapters` | HTTP, UI, storage and clients: everything that talks to the outside.     |
| `entry`    | The entry point that wires everything together.                          |

A role is a list of globs from the project root. A package has the first listed role that names it,
so `core` listed before `adapters` takes an engine's `domain` and `port` folders out of the
engine's folders. `features:<name>` says which feature owns a package, so a package can be one
feature's adapter. Nothing is guessed from a path: until a role or a feature is declared, nothing
is checked. The former names `domain`, `cmd` and `slices` read as `core`, `entry` and `features`,
and init writes the new ones back.

## The rules

1. A feature reaches core only through core's port. It imports core, and never an adapter, not
   even core's own.
2. Core imports no framework and no adapter. It may import core, the standard library and a
   third-party package only if `anti-slop.yaml` names it, under `go.core_imports` for core's code
   and `go.core_test_imports` for its tests (a decimal or UUID library, `pgregory.net/rapid`).
3. Features don't import each other.
4. Only entry wires adapters. No package but `entry` imports an adapter. An adapter may import
   core and the feature that owns it.
5. No `../` across packages. Go has no relative imports in module mode, so there is nothing to
   write for it.

The rules report on changed lines, like the other import findings, and the lint task still
succeeds. A package no role names is not judged and may be imported by any package but core.

## Go

Go keeps the layout of go-template-itos decision 0011, with itos-container's default-deny rules.
An engine is `internal/engine/<name>/`: its `domain`, `port` and `port/porttest` folders are core
and its other folders are adapters. A feature is a slice, `internal/slices/<command>/`: its
`command`, `domain` and `port` folders are the feature itself, and its other folders are adapters
the feature owns. Entry is `cmd/<binary>`. The declaration for that layout:

```sh
anti-slop init \
  --roles 'core=internal/engine/*/domain/**,internal/engine/*/port/**' \
  --roles 'features=internal/slices/*/command/**,internal/slices/*/domain/**,internal/slices/*/port/**' \
  --roles 'adapters=internal/engine/**,internal/slices/**' \
  --roles 'entry=cmd/**' \
  --roles 'features:doctor=internal/slices/doctor/**'
```

Init writes `.anti-slop/go-arch-lint.yml`, a [go-arch-lint](https://github.com/fe3dback/go-arch-lint)
configuration. Its components are `core`, `features`, `adapters` and `entry`, with `feature-<name>`
and `adapters-<name>` for the packages a feature owns, and `unassigned`. Rows from itos-container:

| Rule | Import                                                                                      | Result                                                 |
| ---- | ------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| 1    | `internal/slices/doctor/command` imports `internal/engine/readiness/port`                   | allowed                                                |
| 4    | `internal/slices/doctor/inspection`, an adapter doctor owns, imports `.../readiness/domain` | allowed: an adapter may import core                    |
| 1, 4 | `internal/slices/doctor/command` imports `internal/engine/readiness/disk`                   | reported: a feature imports an adapter                 |
| 2    | `internal/engine/readiness/domain` imports `internal/engine/readiness/disk`                 | reported: core imports an adapter                      |
| 2    | `internal/engine/readiness/domain` imports a CLI framework                                  | reported: core imports a framework                     |
| 3    | `internal/slices/doctor/...` imports `internal/slices/run/...`                              | reported: a feature imports another feature            |
| 4    | `cmd/itos-container/main.go` imports `.../readiness/disk` and `.../doctor/inspection`       | allowed: entry wires adapters                          |

Core's allowed third-party packages are two lists in `anti-slop.yaml`. Init turns them into
go-arch-lint vendors that only core's component may use; every other component may import any
third-party package. go-arch-lint reads a package's test files with the package, so the two lists
are one allowance for it.

```yaml
go:
  core_imports: []                      # e.g. github.com/shopspring/decimal
  core_test_imports: [pgregory.net/rapid]
```

Edit the roles, not the file: the next init rewrites `.anti-slop/go-arch-lint.yml`, removes it when
the roles name no package, and refuses a file at that path it did not write. The file excludes
`third_party/licenses`, where the notices task copies the sources of dependencies, and init lists no
package under it. A project without a `go.mod` gets none of this.

Python and Kotlin come later with import-linter and Gradle modules or Konsist.

## TypeScript

A project with TypeScript source declares the same roles under `typescript` in `anti-slop.yaml`, or
with `--roles` in a project that has no Go (with Go the flags stay Go's). A glob names files from the
project's root: `packages/core/**` or `packages/core` is every file below the folder, and
`apps/api/src/server.ts` is one file. Roles, features, first-listed-role order and the flag merge are
Go's; a feature named alone has the role `features`. The init and the test are
`features/init_typescript_test.go` (`TestInitTypeScriptRoles`) and
`features/init_typescript_imports_test.go` (`TestInitTypeScriptImportRules`).

```sh
anti-slop init \
  --roles 'core=packages/core/**' \
  --roles 'adapters=apps/api/src/store/**,packages/api-client/**' \
  --roles 'entry=apps/api/src/server.ts,apps/web/src/main.tsx' \
  --roles 'features:x=apps/api/src/routes/x/**,apps/web/src/routes/x/**' \
  --roles 'features:y=apps/api/src/routes/y/**,apps/web/src/routes/y/**'
```

Core's allowances are `typescript.core_imports` and `typescript.core_test_imports`, npm package names
in `anti-slop.yaml`:

```yaml
typescript:
  core_imports: [zod]
  core_test_imports: [fast-check]
```

Init writes the roles into `oxlintrc.json`, beside the landmines extension and the ignores, as
overrides of Oxlint's upstream [`no-restricted-imports`](https://oxc.rs/docs/guide/usage/linter/rules/eslint/no-restricted-imports.html),
each scoped to the files its role declares. The generated file starts with a header comment, so a
later init replaces it, and Oxlint reads the comment. Until a role or a feature is declared the file
has no override, and an `oxlintrc.json` you wrote yourself, with no header, is refused as it was. The
reviewdog runner is unchanged, so the findings show on changed lines only, as every lint finding does.

| Role     | May import                                          | May not import                                                          |
| -------- | --------------------------------------------------- | ----------------------------------------------------------------------- |
| core     | core, the platform's own modules, `core_imports`    | any other dependency of a `package.json`, any other role's files        |
| feature  | core, the features no feature owns, its own files   | adapters, entry, another feature                                        |
| adapters | core, its own files, a feature that holds it        | other adapters (each glob is one), other features, entry                |
| entry    | everything                                          |                                                                         |

Core's tests, which are the `*.test.*` and `*.spec.*` files and the `__tests__` folders of core's
globs, may also import `core_test_imports`. A test is found within the folder depth and the file
name its core glob takes: `src/*.ts` holds `src/index.test.ts`, not `src/ui/view.test.ts`, which
keeps the role that names it. Core's deny list is every dependency of the root and of
each workspace `package.json`, dependencies, devDependencies, peerDependencies and
optionalDependencies, less what core may import and the workspace packages core's own globs hold, so
`react/jsx-runtime` is caught by `react`. To refresh it after adding a dependency, run `anti-slop init`
again: it reads every `package.json` outside `node_modules` and rewrites `oxlintrc.json`.

Rule 5 has no upstream rule in Oxlint 1.92.0: `import/no-relative-packages` is refused with
`Rule 'no-relative-packages' not found in plugin 'import'`. Init writes it as patterns instead, one
for each workspace package that a relative specifier could reach from the files of a glob, so a
file that does not exist yet is covered. The root `package.json` is a package too: its files, such
as `src/main.ts`, may not reach into a workspace package by `../packages/core/src/index` either.
A parent import within one package is allowed.

What the static patterns cover. They match the text of a static `import` or `export ... from`:

- a package by its name, `@app/api-client` and anything under it, for an adapter, an entry or a
  feature that a `package.json` names, when a glob holds the whole package folder;
- a relative specifier to the folder or file of a role, from the files of a glob and from any
  folder below the folder the glob fixes (`apps/api/src/routes/x` for `apps/api/src/routes/x/**`),
  with the file extension or without. Up to four folders deep the pattern counts the `../`; below
  that a `**` segment stands for the rest, so no folder is left out, and a specifier that climbs
  that far may match a path with a real folder among its `../`;
- a specifier with no `../`, `./my-app` or `./store/db`, from a file that sits beside or above
  what it imports, as in a starter project whose core, adapter and entry are files of one folder.
  Its pattern leads with `**/`, so it also matches a longer path that ends the same;
- an npm dependency, and its subpaths, for core.

They do not cover a path alias from `tsconfig.json`, a computed `import()` or `require`, or a
specifier that reaches a file by a symbolic link. A feature's own adapters are the adapters whose
folder a feature's glob holds, such as `apps/api/src/routes/x/store/**` in feature `x`, and an
adapter may import the feature that holds it.
Files no role names are not judged and may be imported by any file but core's, which has no way to
tell them from a dependency. Two roles that name the same file give it the first role listed;
a feature's files are before the role `features` itself.

go-arch-lint is pinned in `mise.toml` and `mise.lock` with the checksum of each archive from its
[release](https://github.com/fe3dback/go-arch-lint/releases/tag/v1.19.2). The generated golangci-lint
plugin also holds the `suppressions` rule, which reports a `//nolint:depguard` and a `//nolint`
that names no linter, the two comments that would hide an import from the check. Run it alone with
`anti-slop suppressions ./...`.

When no role or feature is declared there is no policy file. The lint task then prints that no
roles are declared, finds nothing and succeeds, and no owner is guessed from a path.

## Queries and commands (CQRS)

This is a convention, not a rule. Code is written CQRS-style, and a project can copy this paragraph
into its `AGENTS.md`. Init doesn't write that file: it is the project's own.

> Each feature is a query or a command. A query returns data and changes nothing. A command changes state and returns at most an id. A screen reads through `useQuery` and changes through `useMutation`.

Only if the convention slips: split each port into a Reader and a Writer with an import rule per
feature kind (a query imports only Readers), run queries in read-only transactions, and export the
API client's reads and writes from separate entry points.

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
