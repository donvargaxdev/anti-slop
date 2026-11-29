package conditions

import _ "embed"

// Source is the analyzer source used in the generated lint plugin.
//
//go:embed conditions.go
var Source string
