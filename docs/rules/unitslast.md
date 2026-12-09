# unitslast

`anti-slop unitslast` reports a Go declaration whose name leads with a unit or qualifier, such as
`maxLatencyMs` or `msTimeout`, which should end with it. It prints
`path:line:col: unitslast: <reason>` and exits 0 on findings.
