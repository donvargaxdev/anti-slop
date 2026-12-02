# Init registers Git's native config hooks from a tracked file the local config includes

Issue [#36](https://github.com/donvargaxdev/anti-slop/issues/36), part of
[#29](https://github.com/donvargaxdev/anti-slop/issues/29), asks `anti-slop init` to run gofmt on the staged
Go files before a commit and `go vet ./...` before a push, using Git's own configuration hooks (Git 2.54 and
later) and no hook scripts.

Init writes the two named hooks `anti-slop-pre-commit` and `anti-slop-pre-push` into
`.anti-slop/hooks.gitconfig`, a file the project tracks, and has the local Git configuration include it once with
`git config --local --add include.path`. A hooks file in the tree is reviewed and shared like the other
generated configuration, while the include, which Git does not read from the tree, is the one step that stays
local. The include is the absolute path of the file: a relative one is read from the Git directory, which is not
the project's root in a linked work tree. In a linked work tree the include goes in that work tree's own
configuration (`git config --worktree`, with `extensions.worktreeConfig` enabled), because the local configuration is
shared and would leave the other work trees with a dangling include once this one is pruned; a bare repository's
work tree is left for a later init. Init adds the include only when the project is the top of a Git work
tree and Git is installed, and then only when no `include.path` already names the file; otherwise it still
writes the file and a later init, run in the repository, adds the include. It runs Git without the caller's
`GIT_DIR`, `GIT_WORK_TREE` and `GIT_INDEX_FILE`, so a hook that runs init cannot point it at another repository.

The file and the two events are the same for every project, a docs-only one with no `go.mod` included. Each
detected language adds its own commands to them, run in order and stopping at the first failure; with none, the
command is `:` and the hooks run cleanly. Only a project with a `go.mod` and Go files gets the Go commands. Git
appends the event's arguments to a command it runs by the shell, such as the remote of a push, so each command
ends in a comment that keeps them from reaching the last command.

The gofmt command rewrites each staged Go file and stages it again. A file that also has changes not staged is
never staged whole: it is refused while it is not formatted, so the commit never takes in a change the author
left out. It reads the staged names with `-z`, so a name with a space or a newline is one file. Files
the work tree holds that are not staged are never read.

Init owns only the two sections it names. It reads an existing file, replaces its own sections where they stand,
adds the missing ones at the end, and keeps every other line, so a hook the project added, a comment and any other
setting stay. A file that is not a regular file is refused. Init adds no scripts under `.anti-slop/`, no tool and so no
pin: gofmt and `go vet` come with the Go toolchain the project already builds with. The earlier hooks the
documentation shows, such as `hook.anti-slop.command` for the lint task, are the project's own settings and
are untouched.

## Upstream tools considered

- [Git configuration hooks](https://git-scm.com/docs/git-hook) are the mechanism, in Git 2.54 and later.
- [`mise generate git-pre-commit`](https://mise.jdx.dev/cli/generate/git-pre-commit.html) writes a script in
  `.git/hooks`, which is neither tracked nor native configuration, and it holds one task.
- [pre-commit](https://pre-commit.com), [lefthook](https://github.com/evilmartians/lefthook) and
  [husky](https://typicode.github.io/husky/) are hook managers that add a tool and a configuration language to
  the project.

## Why they do not fit

The task asks for native Git configuration and no scripts, which the first needs and the others replace with a
tool of their own. Git offers no tracked place for hooks apart from an include, so init writes the include.
