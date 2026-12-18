# Attribution through REUSE for every project

`anti-slop init` now also pins `pipx:reuse` and the `aqua:astral-sh/uv` that installs it in `mise.toml` and `mise.lock`, writes the lock it installs from under
`.mise/locks/pipx-reuse/`, a `reuse` task that reports and does not fail, an `attribution` task, and a starter
`REUSE.toml` when you have none. Run init again and then `mise install --locked`: init merges into `mise.toml` and
`mise.lock` and keeps your entries (`docs/upgrading/0086-mise-merge.md`). A `REUSE.toml`, a `NOTICE` and your licence
files are kept as they are. List your own paths and licences in `REUSE.toml`, add each licence text to
`LICENSES/<SPDX-ID>.txt`, and see `docs/init-checks/attribution.md`.
