# recursion

The `recursion` slice uses the checker port through the typed analyzer adapter at
`internal/engine/checking/loader`, which requests type information through `go/packages`.
The `internal/rules/recursion` analyzer reports named functions and methods in cycles of up to
