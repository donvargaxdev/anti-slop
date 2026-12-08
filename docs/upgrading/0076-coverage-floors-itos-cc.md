# Coverage floors from itos-cc

For a project with a `go.mod`, `anti-slop init` now pins `"github:donvargax/itos-cc" = "0.60.0"` in `mise.toml`
and `mise.lock`, and the `coverage` task is `itos-cc coverage floors` in place of `go test -cover ./...`. The task
holds each package of a declared role or slice to 80% in `itos-cc.yaml`, which init writes or merges into, keeping
your other settings such as `coverage.scenario_command`. Init refuses to replace a generated file whose contents
differ, so delete the generated `mise.toml` and `mise.lock` of the earlier init and run it again, then run
`mise install --locked`. Read `docs/init-checks/coverage.md`.
