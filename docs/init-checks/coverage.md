# Coverage task

- Start: `init/project/coverage.go` and `templates/coverage.toml`, one line of
  `go test -cover ./...`.
- Test: `go test ./features -run 'TestInitWritesNoScripts|TestInitGoCoverageReport'`
  (`features/init_scripts_test.go`) over the binary.
