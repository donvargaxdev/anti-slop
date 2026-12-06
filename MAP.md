# Map

Where to start in each part of the code: the files to read first, the fake for its port and the
test command. Add an entry for each slice or domain; say where to look, not what the code does.

## Import rules

- Start: `.golangci.yml`, each package's role by its path, and `anti-slop.yaml`, the declared
  roles, from which `anti-slop init` writes `.anti-slop/go-arch-lint.yml`, the owner-scoped
  arrows depguard cannot hold.
- Test: `mise exec -- go-arch-lint check --arch-file .anti-slop/go-arch-lint.yml --project-path .`

## CLI

- Start with `cmd/anti-slop/main.go` for assembly and `internal/cli` for the shared UI.
- Scenarios are in `features/cli.feature` and `features/completion.feature`. Both drivers share
  `features/steps.go`.
- Test: `go test ./cmd/anti-slop ./internal/cli`

## Release

- Start: `release.yml`, `.goreleaser.yaml` (kos: the image, off), `cliff.toml` (the notes).
  svu, git-cliff and GoReleaser are pinned in `mise.local.toml`. `mise run notices` saves the
  dependencies' licences.
- Test: the release runs in CI only; `goreleaser check` in `ci.yml` checks its config.

## Pinned tools

- Start: `mise.toml` and `mise.lock`, which `anti-slop init` merges its marked entries into (`mise run lint`, `coverage`,
  `notices`, `secrets`; `.mise.toml` holds `scenario-list`, this repository's own task), and
  `.github/actions/mise`, which CI installs them with. `tools/bin/pinned` still launches the
  nightly's tools until their steps move.
- Test: `go test ./tools/pinned/...`, against a local release server.

## Nightly

- Start: `.github/workflows/nightly.yml`, which calls `mise run coverage` and `properties`
  (`.mise.toml`) and `itos-cc tests report`, which writes the issue body, and runs
  `tools/bin/nightly-fuzz` until itos-cc runs the fuzz targets (donvargax/itos-cc#97). Fuzz
  targets are `Fuzz*` tests.
- Test: runs in the nightly.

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

## Init slice

- Start with `internal/slices/init/domain/init.go` and the project port in `port/project.go`.
- The disk adapter and native configuration templates are in `internal/slices/init/project`.
  The in-process driver binds the project fake in `internal/slices/init/port/porttest`.
- Each check init configures has its map lines in its own file in `docs/init-checks/`; start with
  its `README.md`.
- An existing `.golangci.yml` or `.custom-gcl.yml` is merged by `project/golangci.go` over the YAML merge in
  `project/yamlmerge.go`, which is init itself and no check; scenarios: `features/init_golangci_test.go`,
  notes on `Disk.Notes`; see `docs/init.md`.
- The CLI behavior is in `features/init.feature`. Use `sh tools/check-init-fixture.sh` for the
  executable fixture with locked tools and Git history.

## Suppressions rule

- Start with `internal/rules/suppressions/suppressions.go` and its catch and leave fixtures.
- The command is `internal/slices/suppressions/command`, bound like `conditions`.
- Scenarios are in `features/suppressions.feature`.
- Run `go test ./internal/rules/suppressions/... ./cmd/anti-slop -run 'Suppressions'`.

## New tools rule

- Start with `internal/slices/new-tools/domain/check.go` and the change port in
  `internal/slices/new-tools/port`. The Git adapter is in `gitrepo` and the fake is in
  `port/porttest`.
- The tests in `features/new_tools_test.go` build the CLI and compare commits in temporary
  Git repositories.

## Clock polling rule

- Start with `internal/rules/clockpoll/clockpoll.go` and its catch and leave fixtures.
- The command is `internal/slices/clockpoll/command`, using the shared typed analyzer adapter.
- Scenarios are in `features/clockpoll.feature`.
- Run `go test ./internal/rules/clockpoll/...` and `go test ./cmd/anti-slop -run Clockpoll`.
