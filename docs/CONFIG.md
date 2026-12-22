# Configuration format guidelines

These rules cover every file this project reads or writes as its own configuration. They
apply whatever the project's language or interface. Formats that belong to other tools, such
as `go.mod`, a linter's settings, or CI workflows, follow those tools' rules
instead.

The project's one configuration file is `anti-slop.yaml`, described at the end of this guide. The
loader refuses what rules 1 to 5 refuse, and writes the file as rule 17 says. There is no schema
and no command that prints defaults yet. Each rule's source is named. An interface's own guide covers how configuration
is found and how flags and environment variables override it. Where the project has a command
line, that guide is `docs/CLI.md`.

The rules are adapted from [itos-template](https://github.com/donvargax/itos-template)'s
`docs/CONFIG.md` with its owner's permission (`CONTRIBUTORS.md`).

## Sources

| Key    | Source                                                                                                                                   |
| ------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| K8S    | Kubernetes API Conventions, <https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md> |
| AIP    | Google API Improvement Proposals, <https://google.aip.dev>; the number after the key names the proposal, for example AIP `126`           |
| CLIG   | Command Line Interface Guidelines, <https://clig.dev>, `#configuration`                                                                  |
| JSON   | RFC 8259, The JavaScript Object Notation (JSON) Data Interchange Format, <https://www.rfc-editor.org/rfc/rfc8259>                        |
| YAML   | YAML Ain't Markup Language, version 1.2.2, <https://yaml.org/spec/1.2.2/>                                                               |
| SCHEMA | JSON Schema, <https://json-schema.org>                                                                                                   |
| OWNER  | The principles of itos-template's owner, carried from itos-template                                                                      |

## Principles

- **Convention over configuration, made visible.** A key may have a default, so a file says only
  what differs. Every default is written down and can be printed, so a reader never has to guess
  one (OWNER). A reader cannot learn a convention from the file alone, so the tool that reads the
  file shows it.
- **Explicit is better than implicit.** A value that changes what a tool does is written in the
  file or shown as a default, never inferred from something else (OWNER).
- **JSON is the data model, YAML its syntax.** A file is plain JSON data: objects, arrays,
  strings, numbers, booleans and null (JSON). People write it as YAML, which also reads JSON
  (YAML), so a tool may write JSON into the same `.yaml` file and it reads the same (OWNER).
- **No language of our own.** A format that needs loops, functions or shared fragments is a job
  for a configuration language that outputs JSON, such as CUE, Pkl, Jsonnet or Dhall. That
  language runs on the author's side, and the project reads only its output (OWNER).

## Rules

### Reading a file

1. Read a file as YAML into JSON's data model, and refuse anything JSON cannot express. That
   means custom tags (`!!python/object`, `!foo`), more than one document in a file, anchors,
   aliases and merge keys (`&x`, `*x`, `<<`), keys that are not strings, and a key given twice.
   A tag can make a reader build an arbitrary object (the class of CVE-2022-1471), and an alias
   can expand without bound (the "billion laughs" of CVE-2019-11253). Treat every file as
   untrusted. The rule refuses only what JSON cannot express, not every YAML spelling: quotes,
   comments and block or flow style are accepted. So is the non-specific tag `!`, which builds
   nothing and is read as if it were not there (OWNER; YAML; JSON).
2. Refuse a key the format does not list, so a misspelt key never passes for an option (K8S;
   OWNER).
3. Name every problem at once, each by the path of its key from the top (`servers[1].port`), so
   an author fixes them all in one go (AIP `193`).
4. Check every value before using any. A reference to another part of the file names something
   the file holds, a pattern is valid, and a value is one its key accepts.

### Versions and change

5. Begin every file with `version`, an integer. A tool refuses a file whose version it does not
   know, so an earlier tool never misreads a file written for a later one (K8S).
6. A new key comes with a new version that names it. A tool keeps reading every earlier version
   as it was written (K8S; AIP `180`).
7. Removing a key, renaming it or changing what a value means is a breaking change. It needs a
   major release and an upgrade note telling authors what to change (AIP `180`).

### Shape

8. Name keys in snake case, the same style in every file (AIP `140`).
9. Write a list of named things as a list of objects, each with its `name`, never as an object
   keyed by name. A list keeps its order, and every entry stays the same shape (K8S, "Lists of
   named subobjects preferred over maps").
10. Prefer a string from a known set over a boolean for anything that may grow a third value. Prefer
    a list over a single value for anything that may hold more than one (`scans: [credentials]`)
    (K8S, "Primitive types"; AIP `126`).
11. Write paths relative to the file, with `/` as the separator on every system.
12. Keep a value whole. A command is a list of words (`[go, test, ./...]`), not a string a tool
    splits.
13. Hold no secrets. A credential belongs in the environment or a secret store, never in a file
    the repository keeps (`docs/security.md`).

### Defaults and documentation

14. Document every key where people read the format: its type, whether it is required and its
    default, with an example.
15. Let the tool print a file as it read it, with every default filled in, so convention stays
    visible (OWNER; CLIG `#configuration`).
16. Publish a JSON Schema for each format, versioned with it. An editor can then check and
    complete a file, and any tool that writes one has a contract to follow (SCHEMA).

### Writing a file

17. A tool writes a file in the format's own key order, one key per line, using no YAML-only
    feature. What it writes then reads back the same, and a diff shows only what changed.

## anti-slop.yaml

`anti-slop init` writes `anti-slop.yaml` in the project's root for every project and reads it back
on every run. It holds the roles the layer and coverage checks read (decision 19). Nothing in it
is guessed from a directory's name: `init` detects only the language, the module path in `go.mod`
and the tool configuration it writes, so a project that declares no role has none, and
role-based rules only report until it declares one.

| Key                | Type             | Required | Default | Meaning                                                              |
| ------------------ | ---------------- | -------- | ------- | -------------------------------------------------------------------- |
| `version`          | integer          | yes      |         | The format's version, `1`.                                          |
| `go.module`        | string           | no       | none    | The module path `init` found in `go.mod`; `init` keeps it current.          |
| `go.roles`         | list of objects  | no       | `[]`    | Roles, in order; a package has the first role that names it.         |
| `go.roles[].name`  | string           | yes      |         | One of `core`, `features`, `adapters`, `entry`, each at most once. The former `domain`, `slices` and `cmd` read as `core`, `features` and `entry`. |
| `go.roles[].paths` | list of strings  | yes      |         | Globs of the package directories that have the role.                 |
| `go.features`      | list of objects  | no       | `[]`    | Features, in order; a package belongs to the first feature that names it. The former key `go.slices` reads the same. |
| `go.features[].name` | string         | yes      |         | Letters, digits, `-` and `_`, each name once.                       |
| `go.features[].paths` | list of strings | yes     |         | Globs of the package directories the feature owns.                   |
| `go.core_imports`  | list of strings  | no       | `[]`    | Third-party packages, as import paths, that core's code may import. A path covers the packages under it. |
| `go.core_test_imports` | list of strings | no   | `[]`    | Third-party packages core's tests may import too, such as `pgregory.net/rapid`. |
| `typescript.roles`, `typescript.features` | lists of objects | no | `[]` | The same as `go.roles` and `go.features`, for a project with TypeScript source. A glob names files from the project root: a directory, such as `packages/core`, holds the files below it, and `apps/api/src/server.ts` is one file. `*`, `?` and `**` work as for Go, and the role names are `core`, `features`, `adapters` and `entry` only. |
| `typescript.core_imports` | list of strings | no | `[]` | npm packages, by name (`zod`, `@scope/name`), that core's files may import. A name covers its subpaths. |
| `typescript.core_test_imports` | list of strings | no | `[]` | npm packages core's tests may import too, such as `fast-check`. |
| `doc_caps`         | map              | no       | five caps | Path of a document to the most characters it may hold. Absent: `init` writes `AGENTS.md: 8192`, `MAP.md: 2048` and 2048 for each of the three always-read architecture sections. `{}` caps nothing. |

A package that no role names and a feature owns has the role `features`. A package a feature owns
may have another role, such as `adapters`: it is that feature's adapter. A glob is a package
directory from the file's folder, written with `/` (rule 11): `*` and `?` match inside one
directory name, a whole `**` segment matches any number of directories, none included, and `.`
is the root directory. Brackets, braces, backslashes, `..` and empty segments are refused.

`doc_caps` is a map from a path to a size, not a list of named objects (rule 9), because a path is
unique and the size is its only attribute. A path is a file written from the root with `/`, in
letters, digits and `-_./`, and a size is from 1 to 1073741824. The key is optional and
`version` stays `1`, so a file written before it reads as before, and `init` adds the defaults to it
once and then keeps what is there. The `go` key is left out when a project has no Go and declares
nothing under it. See `docs/init-checks/doc-caps.md`.

```yaml
version: 1
go:
  module: example.invalid/shop
  roles:
    - name: core
      paths:
        - internal/*/model
    - name: entry
      paths:
        - cmd/**
  features:
    - name: billing
      paths:
        - internal/billing/**
  core_imports:
    - github.com/shopspring/decimal
  core_test_imports:
    - pgregory.net/rapid
```

`anti-slop init --roles role=glob[,glob...]` declares the same from the command line, once for each
role, and `features:name=glob` declares a feature. A role or feature named by a flag replaces the globs
of the one in the file and leaves every other as it is; one the file lacks is added after the others.
An unchanged file is not rewritten, so its comments stay; a changed one is written in the format's own order.

A file or a flag that still says `domain`, `slices` or `cmd` (and `slices:name`, and the `go.slices`
key) reads as `core`, `features` and `entry`, so a project that upgrades has nothing to edit. The
next `init` writes the new names back, once, and an unchanged file after that. The rules each role
gets are in `docs/init-checks/import-rules.md`.

For TypeScript the same roles go under `typescript`. Init takes `--roles` for them in a project with
TypeScript source and no Go; in a project with Go the flags stay Go's, and `typescript` is edited in the
file. A role or feature named by a flag replaces the globs of the one in the file as it does for Go, and
the two `core_*imports` lists are read from the file only.

```yaml
version: 1
typescript:
  roles:
    - name: core
      paths:
        - packages/core/**
    - name: adapters
      paths:
        - apps/api/src/store/**
        - packages/api-client/**
    - name: entry
      paths:
        - apps/api/src/server.ts
        - apps/web/src/main.tsx
  features:
    - name: x
      paths:
        - apps/api/src/routes/x/**
        - apps/web/src/routes/x/**
  core_imports:
    - zod
  core_test_imports:
    - fast-check
```

`typescript.core_imports` and `typescript.core_test_imports` name packages, not import paths: a name that
is not an npm package name, `@scope/name` or `name`, is refused. Init turns the declaration into
`oxlintrc.json` (`docs/init-checks/import-rules.md`).
