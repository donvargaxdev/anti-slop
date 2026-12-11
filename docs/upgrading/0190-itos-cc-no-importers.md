# itos-cc 0.62.0 and `itos-cc tests plan --no-importers`

`anti-slop init` now pins `"github:donvargax/itos-cc" = "0.62.0"`, the first release with
`itos-cc tests plan --no-importers`, which plans only the smoke set, the changed scenarios and test functions, and the
`Test:`/`Scenarios:` trailers without running every importing package. Delete the generated `mise.toml` and
`mise.lock` of the earlier init, run it again, then run `mise install --locked`.
