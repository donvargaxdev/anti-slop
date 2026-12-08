# Secret scanning for every project

`anti-slop init` now also pins gitleaks in `mise.toml` and `mise.lock`, writes a `secrets` task, and adds a
gitleaks scan of the staged changes to the `anti-slop-pre-commit` hook, with or without a `go.mod`. Init
refuses to replace a generated file whose contents differ, so to take them, delete the generated `mise.toml`,
`mise.lock` and `.anti-slop/hooks.gitconfig` of the earlier init and run it again (the next init also rewrites
the two hooks it owns in the hooks file), then run `mise install --locked`. Call `mise run secrets` in your CI
for each pull request and push; `docs/init-checks/secret-scanning.md` shows the step. A `.gitleaks.toml` you have is kept.
