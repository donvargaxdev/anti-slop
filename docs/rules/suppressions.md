# suppressions

`anti-slop suppressions` reports a `//nolint:depguard` comment, or a `//nolint` that names
no linter or `all`, in the syntax adapter `comments` uses. It prints `path:line:col: suppressions: <reason>`
and exits 0 on findings. The generated plugin registers it for a project with a `go.mod`.
