package suppressions

import _ "embed"

// Source is the analyzer source used in the generated lint plugin.
//
//go:embed suppressions.go
var Source string
