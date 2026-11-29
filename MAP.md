# Map

Where to start in each part of the code: the files to read first, the fake for its port and the
test command. Add an entry for each slice or domain; say where to look, not what the code does.

## Counting

- Start: `internal/engine/counting/domain/count.go`, the domain, and `port/files.go`, the `Files`
  port it reads through.
- Adapter: `disk/files.go`, the read-only disk implementation.
- Fake: `port/porttest/files.go`, the in-memory `Files`; `files_contract.go`, the contract the
  fake and the disk adapter both pass.
- Test: `go test ./internal/engine/counting/...`

## Import rules

- Start: `.golangci.yml`, each package's role by its path, and `tools/architecture`, the graph
  check for arrows depguard cannot hold; fixtures: `tools/testdata/architecture/cases.json`.
- Test: `tools/bin/architecture-check`.

## Count slice

- Start: `internal/slices/count/command/count.go`, the command's `Query` and handler, with
  `classify.go` and `input.go`; `internal/slices/count/stdin`, its adapter for `-`.
- UI: `internal/cli/cli.go`, shared; `cmd/anti-slop/main.go` assembles.
- Scenarios: `features/*.feature`, steps in `features/steps.go`, run by `cmd`'s
  `scenarios_test.go` and `features/features_test.go`.
- Test: `go test ./cmd/... ./internal/... ./features -count=1`

## Release

- Start: `release.yml`, `.goreleaser.yaml` (kos: the image, off); `tools/bin/`
  `release-version`, `release-notes`, `notices` (`-check` in CI); library: `internal/release`.
- Test: `go test ./tools/bin/release-version/`, likewise `release-notes`, `notices`

## Pinned tools

- Start: `tools/bin/pinned`, the launcher gates run scanners and linters through.
- Test: `go test ./tools/pinned/...`, against a local release server.

## Nightly

- Start: `.github/workflows/nightly.yml` and the `tools/bin/nightly-*` and `e2e-coverage` it
  runs; `nightly-report` writes the issue. Fuzz targets are `Fuzz*` tests.
- Test: `go test ./tools/bin/nightly-report/`; the rest runs in the nightly.

## Comments rule

- Start: `internal/rules/comments/comments.go`, the `go/analysis` pass; fixtures: `testdata/src/catch`
  (must catch) and `testdata/src/leave` (must leave), run by `comments_test.go`.
- Slice: `internal/slices/comments/command` (the `comments` command, its `Patterns` and `Classify`),
  and `internal/slices/comments/loader` (the syntax adapter). The checker port, fake and
  contract suite are under `internal/engine/checking/port`.
- Scenarios: `features/comments.feature`; the ones that load packages are `@binary-only`.
- Test: `go test ./internal/rules/... ./internal/slices/comments/... ./cmd/... -count=1`

## Recursion rule

- Start with `internal/rules/recursion/recursion.go` and its catch and leave fixtures.
- The slice is `internal/slices/recursion/command`, using the shared typed analyzer adapter.
- Scenarios are in `features/recursion.feature`.
- Run `go test ./cmd/anti-slop -run '^TestReportsRecursion$'`.

## Units and qualifiers rule

- Start with `internal/rules/unitslast/unitslast.go` and the CLI fixture test in
  `internal/rules/unitslast/unitslast_test.go`.
- Slice packages are `internal/slices/unitslast/command` and `loader`. The loader uses the
  shared checker port and its contract suite under `internal/engine/checking/port`.
- Scenarios are in `features/unitslast.feature`.
- Run `go test ./internal/rules/unitslast/...` for diagnostics and
  `go test ./cmd/anti-slop -run 'TestClassify|TestChecker'` for classification and loading.

## Conditions rule

- Start with `internal/rules/conditions/conditions.go` and its CLI-tested fixtures.
- The command is in `internal/slices/conditions/command`. The CLI assembly binds its checker.
- Scenarios are in `features/conditions.feature`.
- Run the fixture checks with `go test ./cmd/anti-slop -run '^TestCompoundConditions$'`
  and the package-loading smoke test with `go test ./internal/rules/conditions/...`.

## Function length rule

- Analyzer and fixtures: `internal/rules/funclen`.
- Command: `internal/slices/funclen/command`, using the source adapter shared with `comments`.
- Scenarios: `features/funclen.feature`.
- Test: `go test ./cmd/anti-slop -run TestFunctionLength` checks the fixtures through the CLI.
