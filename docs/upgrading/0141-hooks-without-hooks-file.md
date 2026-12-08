# Git hooks do nothing in a checkout without the hooks file

Run `anti-slop init` again: each hook command in `.anti-slop/hooks.gitconfig` now starts with
`test -f .anti-slop/hooks.gitconfig || exit 0`, so a linked work tree on a branch without that file no longer
fails on the include of the main checkout. Commit the changed file.
