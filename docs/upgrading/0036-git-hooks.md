# Git hooks

`anti-slop init` now also writes `.anti-slop/hooks.gitconfig` and adds it to the local Git configuration
as an `include.path`, in every project. Run init again in each clone and commit the file. It registers
`anti-slop-pre-commit` and `anti-slop-pre-push`; for a Go module the first runs gofmt on the staged Go files and
the second runs `go vet ./...`. Init keeps any other hook in the file and rewrites only those two names.
