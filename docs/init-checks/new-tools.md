# New tools

- Start: `init/project/newtools.go`, its pin, its runner and its registration; the lint task's
  `ANTI_SLOP_MERGE_BASE` export is in `init/project/templates/lint.toml`.
- Test: `go test ./features -run TestInitReportsNewTools` (`features/init_new_tools_test.go`) over the
  binary in a Git fixture with no `go.mod`, and `go test ./internal/slices/init/project`.
