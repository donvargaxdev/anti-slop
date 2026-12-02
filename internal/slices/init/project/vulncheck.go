package project

import (
	_ "embed"
	"strings"
)

//go:embed templates/govulncheck.sh
var vulncheckScriptTemplate string

// vulncheckScriptFile is the check's script, the same for every project.
const vulncheckScriptFile = ".anti-slop/govulncheck.sh"

// govulncheckKey is the mise backend that builds govulncheck from its module. The
// project's own Go builds it, so the pin is the module's version and the h1 checksum
// go.sum holds for it, which the check compares with the one the binary was built from.
const govulncheckKey = "go:golang.org/x/vuln/cmd/govulncheck"

const (
	govulncheckVersion = "1.9.0"
	govulncheckSum     = "h1:12VaqnI9kJfqwRoPptxoqsUhQtdfrSbdksT7X/KY/sc="
)

// vulncheckRunner is the Reviewdog runner of the check. It reports each vulnerability the
// code reaches at the call that reaches it, so a change that adds the call or the
// dependency is the one the task names.
const vulncheckRunner = `  govulncheck:
    cmd: sh ` + vulncheckScriptFile + `
    errorformat: ["%f:%l:%c: %m"]
`

func vulncheckScript() []byte {
	return []byte(strings.NewReplacer("@VERSION@", "v"+govulncheckVersion, "@SUM@", govulncheckSum).
		Replace(vulncheckScriptTemplate))
}
