package flakemask

import _ "embed"

// Source is the analyzer source used in the generated lint plugin.
//
//go:embed flakemask.go
var Source string
