package funclen

import _ "embed"

// Source is the analyzer source used in the generated lint plugin.
//
//go:embed funclen.go
var Source string

// CasesSource is the test-table exemption source used in the generated lint plugin.
//
//go:embed cases.go
var CasesSource string
