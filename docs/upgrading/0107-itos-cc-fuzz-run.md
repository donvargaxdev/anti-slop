# itos-cc 0.61.1 and `itos-cc fuzz run`

`anti-slop init` now pins `"github:donvargax/itos-cc" = "0.61.1"`, the first release with `itos-cc fuzz run`, which
runs every Go fuzz target for a bounded time and writes each failing input to `--findings`. Delete the generated
`mise.toml` and `mise.lock` of the earlier init, run it again, then run `mise install --locked`.
