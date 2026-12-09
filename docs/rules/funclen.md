# funclen

`anti-slop funclen` reports a function, method or function literal with more than 70 physical
lines between its body braces. The brace lines of the body are outside the count. Generated
files are skipped. The command prints `path:line:col: funclen: <reason>` and exits 0 on findings.

In `_test.go` files, the rule recognizes case literals written directly in a range
expression, as in `for _, tc := range []testCase{…}`. It also recognizes
`cases := []testCase{…}` immediately followed in the same statement list by
`for _, tc := range cases`, including when the range has a label. An adjacent
block, `if` branch or `for` body can begin with that range, as can the callback
of an adjacent `t.Run` call. The `if` and `for` headers in this pattern have no
initializer, and the callback keeps the outer table name in scope.

An `if` without an initializer immediately before the range can also supply the
table. A branch qualifies when its sole statement assigns the literal to the
ranged variable, as in `cases = []testCase{…}`. Both branches can qualify.

Literal lines count when the range uses an alias or a slice expression such as
`cases[:]` or `cases[1:]`. They also count when matching the table to the range
would require following assignments through a loop, including when an early
`break` could preserve the table for a later range.

Only the physical lines spanned by case elements inside the literal's brace
lines are exempt. The literal's brace lines, blank lines and comments between
elements, setup, labels, loop and assertions all count.

For a multiline `cases := []testCase{…}` followed immediately by a three-line range
over `cases` with one assertion, the two literal brace lines and the three loop
lines give five counted lines. Add 65 setup lines and the body passes at 70.
Add one more setup line and the rule reports 71.
