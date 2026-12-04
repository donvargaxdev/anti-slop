# Coverage task

- Start: `init/project/coverage.go` and `templates/coverage.toml`, one line of
  `go test -cover ./...`.
- Test: `go test ./features -run 'TestInitWritesNoScripts|TestInitGoCoverageReport'`
  (`features/init_scripts_test.go`) over the binary.

## Coverage report

A project with a `go.mod` also gets a `coverage` task in `mise.toml`, whatever roles it declares. It is one
line, `go test -cover ./...`, so it prints each package's statement coverage and fails only when a test
fails. It holds no floor and merges no scenario coverage: a package below 80% is printed and the task
still passes. Per-package floors wait for a command in itos-cc
(donvargax/itos-cc#92), which init will then call. The
roles in `anti-slop.yaml` stay, since the import rules read them. A project without a `go.mod` gets no
task.

```sh
mise run coverage
```
