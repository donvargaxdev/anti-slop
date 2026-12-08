# Licence notices for a Go module

For a project with a `go.mod`, `anti-slop init` now also writes a `notices` task and the pinned go-licenses in
`mise.toml` and `mise.lock`. Init refuses to replace a generated file whose contents differ, so to take them,
delete the generated `mise.toml` and `mise.lock` of the earlier init and run it again, then run
`mise install --locked` and `mise run notices`. The task saves the dependencies' licences to
`third_party/licenses` and changes no other file. Read `docs/init-checks/licence-notices.md` for what it saves.
