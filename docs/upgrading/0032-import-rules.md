# Import rules for a Go module

For a project with a `go.mod`, `anti-slop init` now writes more: the pinned go-arch-lint in
`mise.toml` and `mise.lock`, its runner in `.reviewdog.yml`, and the `suppressions` rule in the
plugin under `.anti-slop/go/`. Init refuses to replace a generated file whose contents differ,
so to take these, delete the generated files of the earlier init and run it again, then run
`mise install --locked`. Read `docs/init-checks/import-rules.md` for the roles that turn the rules on.
