# Git hooks

- Start: `init/project/hooks.go` (the merge into `.anti-slop/hooks.gitconfig` and the local
  include) and `init/project/gohooks.go` (the Go commands and the check that registers them).
- Test: `go test ./features -run TestInitNativeGoHooks` (`features/init_hooks_test.go`) over
  the binary and real hooks.

## Git hooks

Every project gets Git's own configuration hooks (Git 2.54 or later), written to
`.anti-slop/hooks.gitconfig`, a file you track, and included once by the local Git configuration
(`git config --local --get-all include.path`). The hooks are named `anti-slop-pre-commit` and
`anti-slop-pre-push`, and the file and the two events are the same whether or not the project has a
`go.mod`. Each detected language adds its own commands to them, and every project gets the secret scan
before a commit; an event that has no command runs `:` and passes. Check them with `git hook list pre-commit`.

| Language | Event | Command |
| --- | --- | --- |
| Go, with a `go.mod` | pre-commit | gofmt on each staged Go file, which is staged again once formatted |
| Every project | pre-commit | `mise exec -- gitleaks git --staged --redact`, after gofmt; a finding refuses the commit |
| Go, with a `go.mod` | pre-push | `go vet ./...`; a diagnostic stops the push |

A staged Go file that also has changes you have not staged is not staged whole: the commit is refused
while that file is not formatted, so run `gofmt -w` on it. A file you have not staged is never read or
changed. Init adds no script. gofmt and `go vet` come with Go; gitleaks is pinned in `mise.toml` (see Secret scanning).

Init rewrites only the two hooks it names, in place, and keeps every other hook, setting and comment in the file,
and the other hooks and `include.path` entries of your Git configuration. It adds the include only in the
top directory of a Git work tree; elsewhere it writes the file and a later init, run in the repository, includes
it. In a linked work tree the include goes in that work tree's own configuration, so pruning it leaves the
others untouched. The include is local to a clone, so run init, or `git config --local --add include.path <path to the file>`,
in each new clone.

Every checkout of a repository shares one local configuration, so the include reaches a linked work tree too,
including one on a branch that has no `.anti-slop/hooks.gitconfig` and none of the tools the hooks call. Both
commands start with `test -f .anti-slop/hooks.gitconfig || exit 0`, which Git runs from the top of the work tree:
a checkout without the file runs nothing and passes.
