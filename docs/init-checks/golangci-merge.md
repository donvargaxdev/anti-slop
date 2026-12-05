# Golangci-lint merge

- Start: `internal/slices/init/project/golangci.go` (the merge of `.golangci.yml` and
  `.custom-gcl.yml`) over `project/yamlmerge.go` (the YAML node merge); notes go to `Disk.Notes`.
- Test: `go test ./features -run TestInitMergesAnExistingGolangciConfig` over the binary, scenarios in
  `features/init_golangci_test.go`; unit tests in `project/golangci_test.go`.

## Merging into an existing golangci-lint file

A project's own `.golangci.yml` is merged into, never refused, so long as it is a golangci-lint v2
file (`version: "2"`) that parses. Init refuses, exit 82, a file that is not v2 or cannot be parsed,
and the message says what to change. `.custom-gcl.yml` is merged the same way.

- **Added:** the `anti-slop` custom linter, each of `anti-slop`, `forbidigo`, `funlen`, `nolintlint`
  and `usetesting` that `linters.enable` lacks, init's `forbidigo` pattern and its exclusion rules
  that the project does not already hold, init's `issues` limits, and the settings of a linter the
  project has no settings for.
- **Kept:** `linters.default` (init never sets it: golangci-lint's default is `standard`), the project's
  other linters, settings, exclusions and comments. Where the project sets a value init would set
  differently, such as `default: standard` or another `funlen.lines`, the project's value stays and
  init prints a line on standard error saying so. Init adds no key to the settings of `funlen`,
  `nolintlint` or `usetesting` that the project already has.
- **Ownership:** each entry init adds has a comment above it that names anti-slop init. A later init
  updates those entries in place and drops one it no longer wants, and a second init changes nothing.
  Delete the comment line to make an entry yours.
- **Formatting:** the file is read and written with `go.yaml.in/yaml/v3` nodes, which keep comments
  and the order of keys and lists. They do not keep blank lines, and the first merge writes lists
  indented by two. A file that needs no entry is not rewritten.
