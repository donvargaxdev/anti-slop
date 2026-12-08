# New programs without a decision record

`anti-slop init` now also pins anti-slop in `mise.toml` and `mise.lock` and writes a `new-tools` runner in
`.reviewdog.yml` for every project, and the lint task exports `ANTI_SLOP_MERGE_BASE`. Init refuses to replace a
generated file whose contents differ, so to take them, delete the generated `mise.toml`, `mise.lock` and
`.reviewdog.yml` and run init again, then run `mise install --locked`. The report only warns. Read
`docs/init-checks/new-tools.md`.
