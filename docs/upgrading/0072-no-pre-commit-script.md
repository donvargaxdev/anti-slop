# No `.anti-slop/pre-commit` script

`anti-slop init` no longer writes `.anti-slop/pre-commit`. Nothing ran it: Git runs the hooks in
`.anti-slop/hooks.gitconfig`. Delete the file if an earlier init wrote it, and remove it from the
repository if you committed it.
