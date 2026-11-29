package rules

import "embed"

//go:embed comments/comments.go conditions/conditions.go funclen/funclen.go funclen/cases.go recursion/recursion.go
var Sources embed.FS
