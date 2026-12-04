# New tools

- Start: `init/project/newtools.go`, its pin, its runner and its registration; the lint task's
  `ANTI_SLOP_MERGE_BASE` export is in `init/project/templates/lint.toml`.
- Test: `go test ./features -run TestInitReportsNewTools` (`features/init_new_tools_test.go`) over the
  binary in a Git fixture with no `go.mod`, and `go test ./internal/slices/init/project`.

## New programs without a decision record

Every project gets a `new-tools` runner in `.reviewdog.yml`, with or without a `go.mod` (decision 18,
issue #55). It runs `anti-slop new-tools --base "$ANTI_SLOP_MERGE_BASE"`, and Reviewdog reads the
`path: new-tools: message` lines. The lint task exports `ANTI_SLOP_MERGE_BASE` as the merge base it already
gives Reviewdog's diff, so every linter judges the same change. The report is warn-only: the command exits 0
whatever it finds, so a finding never fails the lint task, the hook or CI. Adding a decision record that names
the upstream tools considered clears it; read the `new-tools` section of `docs/CLI.md`.

The runner needs anti-slop on the PATH, so init pins the version of the anti-slop that wrote the
configuration in `mise.toml` and `mise.lock`, built from its module with the `go` backend, which Go's checksum
database verifies. A binary that knows no version (a build from a checkout with no stamp) pins nothing and
writes no runner. Init writes the pin, the runner and the task's one extra line, and no script.
