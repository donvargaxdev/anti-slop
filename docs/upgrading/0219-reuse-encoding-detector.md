# REUSE runs on Windows and on a Mac without libmagic

The reuse that `anti-slop init` pins now installs with its `charset-normalizer` extra, so it needs no system
library to detect encodings. In a project an earlier release initialized, delete
`.mise/locks/pipx-reuse/6.3.0/pyproject.toml` and `.mise/locks/pipx-reuse/6.3.0/uv.lock`, which init does not
replace. Then run `anti-slop init` and `mise install --locked`, review the diff and commit it.
