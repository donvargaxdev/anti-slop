# Merging into mise.toml and mise.lock

`anti-slop init` now merges into `mise.toml` and `mise.lock` instead of writing them whole, so a project
can add its own tasks and pins to them. It marks each entry it writes with a comment that names
anti-slop init, and a later init updates those entries and keeps the rest. A `mise.toml` an earlier init
wrote has no marks, so init takes every entry in it for yours and leaves it as it is. To let init manage
the entries again, delete `mise.toml` and `mise.lock`, keeping any task or pin you added, run init again, and
add them back. A project that pins Node in `.node-version` no longer gets a `node` pin from init.
[Initialize linting](../init.md#an-existing-mise-configuration) has the rules.
