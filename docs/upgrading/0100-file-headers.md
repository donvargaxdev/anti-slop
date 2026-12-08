# Headers on the files init writes

`anti-slop init` now starts each file it writes whole with a header, and a later init replaces a file
that still has it, so the next upgrade needs no deleting. Files an earlier init wrote have no header,
so init refuses them once: delete `.reviewdog.yml`, `.anti-slop/.gitignore`, `.anti-slop/reviewdog-caps.yml`
and the files under `.anti-slop/go/` and `.anti-slop/vale/`, keeping any you edited, run init again, and
review the diff. `oxlintrc.json` and the lock sidecars under `.mise/locks/` have no
header yet and are refused as before. [Initialize linting](../init.md) says which files follow which header.
