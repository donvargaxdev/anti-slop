package clockpoll

import _ "embed"

// Source is the analyzer source used in the generated lint plugin.
//
//go:embed clockpoll.go
var Source string
