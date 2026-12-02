# Map

Where to start in each part of the code: the files to read first, the fake for its port and the
test command. Add an entry for each slice or domain; say where to look, not what the code does.

## Import rules

- Start: `.golangci.yml`, each package's role by its path, and `tools/architecture`, the graph
  check for arrows depguard cannot hold; fixtures: `tools/testdata/architecture/cases.json`.
- Test: `tools/bin/architecture-check`.

## CLI

- Start with `cmd/anti-slop/main.go` for assembly and `internal/cli` for the shared UI.
- Scenarios are in `features/cli.feature` and `features/completion.feature`. Both drivers share
  `features/steps.go`.
- Test: `go test ./cmd/anti-slop ./internal/cli`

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

## Init slice

- Start with `internal/slices/init/domain/init.go` and the project port in `port/project.go`.
- The disk adapter and native configuration templates are in `internal/slices/init/project`.
  The in-process driver binds the project fake in `internal/slices/init/port/porttest`.
- Roles: the declaration, globs and merge are `internal/engine/roles/domain`, `anti-slop.yaml` is read and
  written by `internal/engine/roles/config` behind the port in `roles/port` (fake and contract in
  `port/porttest`), and `features/init_roles_test.go` runs `TestInitDeclaredGoRoles` over the binary.
- The import rules are `roles/domain/layers.go` (the policy), `init/project/layers.go` (go-arch-lint's
  file) and `features/init_layers_test.go`, which runs `TestInitGoLayerRules` over the binary.
- The coverage task is `init/project/templates/coverage.toml`, one line of `go test -cover ./...`, and the
  vulnerability check is `init/project/vulncheck.go` (its pin and runner). `features/init_scripts_test.go` runs
  `TestInitWritesNoScripts` and `TestInitGoCoverageReport`, and `features/init_vulncheck_test.go` runs
  `TestInitGoVulnerabilityCheck`, over the binary against a fixture database and module proxy.
- The licence notices are `init/project/notices.go` (its pin and the task) and `features/init_notices_test.go`, which
  runs `TestInitGoLicenceNotices` over the binary against a file module proxy and the pinned go-licenses.
- The Git hooks are `init/project/hooks.go` (the merge into `.anti-slop/hooks.gitconfig` and the local include),
  the commands in `init/port/project.go` and `features/init_hooks_test.go`, which runs `TestInitNativeGoHooks`
  over the binary and real hooks.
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
