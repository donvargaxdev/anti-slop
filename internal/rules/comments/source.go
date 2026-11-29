package comments

import _ "embed"

// Source is the analyzer source used in the generated lint plugin.
//
//go:embed comments.go
var Source string
