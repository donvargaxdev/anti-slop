# TypeScript locks ship with the release

`anti-slop init` no longer resolves the Oxlint and Landmines locks against the npm registry. A release
writes the locks it ships, so the same release writes the same bytes on any day and needs no network or
mise for them. Run `anti-slop init` once in a TypeScript project that an earlier release initialized, then
review the diff and commit it. Init replaces a lock sidecar under `.mise/locks/` that still has the
digest `mise.lock` pins for it, and updates the matching `mise.lock` entry. Delete nothing by hand. A
sidecar you edited, which no longer has that digest, is refused, exit 82, as before.
