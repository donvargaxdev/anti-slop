# itos-cc 0.60.1 for repeated coverage runs

For a project with a `go.mod`, `anti-slop init` now pins `"github:donvargax/itos-cc" = "0.60.1"`, which drops the
forced `-count=1` from the Go coverage run, so repeated `mise run coverage` runs can use Go's test cache. The task
stays `itos-cc coverage floors`. Init refuses to replace a generated file whose contents differ, so delete the
generated `mise.toml` and `mise.lock` of the earlier init and run it again, then run `mise install --locked`.
Read `docs/init-checks/coverage.md`.
