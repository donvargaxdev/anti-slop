# Coverage floors and scripts removed

`anti-slop init` no longer writes `.anti-slop/coverage.sh`, `.anti-slop/govulncheck.sh`, `.testcoverage.yml`
or `.anti-slop/coverage-floors.txt`, and no longer pins go-test-coverage. For a project with a `go.mod` it
writes a one-line `coverage` task, `go test -cover ./...`, which prints each package's coverage and fails
only when a test fails, and a `govulncheck` runner of `govulncheck ./...`. Delete the four files from the
earlier init, and delete the generated `mise.toml`, `mise.lock` and `.reviewdog.yml` and run init again, then
run `mise install --locked`. Init sets no `GOTOOLCHAIN`: Go's default switches up to the `toolchain` line of
`go.mod`. The lint task still needs the network to read the vulnerability database. Read `docs/init-checks/known-vulnerabilities.md`.
