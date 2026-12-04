package project

import "github.com/donvargaxdev/anti-slop/internal/slices/init/port"

// govulncheckKey is the mise backend that builds govulncheck from its module with the
// project's own Go. Go's checksum database verifies the modules it builds with.
const govulncheckKey = "go:golang.org/x/vuln/cmd/govulncheck"

const govulncheckVersion = "1.9.0"

// vulncheckRunner is the Reviewdog runner of the check. It reads govulncheck's own report,
// whose trace lines name the call that reaches each vulnerability, so a change that adds
// the call or the dependency is the one the task names. Finding a vulnerability is exit 3,
// which is no failure of the scan. Go's default GOTOOLCHAIN=auto switches to the toolchain
// line of go.mod when the local Go is older, so nothing is set here.
const vulncheckRunner = `  govulncheck:
    cmd: govulncheck ./... || [ $? -eq 3 ]
    errorformat: ["%.%#: %f:%l:%c: %m"]
`

func init() {
	register(check{name: "known-vulnerabilities", doc: "known-vulnerabilities.md", plan: func(stacks port.Stacks) *contribution {
		if !stacks.Vulncheck {
			return nil
		}
		return &contribution{
			tools:  []tool{{key: govulncheckKey, version: govulncheckVersion}},
			runner: vulncheckRunner,
		}
	}})
}
