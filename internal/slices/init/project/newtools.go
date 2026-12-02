package project

import "github.com/donvargaxdev/anti-slop/internal/slices/init/port"

// antiSlopKey is the mise backend that builds anti-slop from its module with the project's
// own Go, as it builds govulncheck. Go's checksum database verifies the module at the pinned
// version, so the pin carries no checksum beside it.
const antiSlopKey = "go:github.com/donvargaxdev/anti-slop/cmd/anti-slop"

// newToolsRunner is the Reviewdog runner of the new-tools report. The lint task exports the
// merge base it gives Reviewdog's diff as ANTI_SLOP_MERGE_BASE, so the report compares the
// same commits. The command prints one "path: new-tools: message" line for each program and
// exits 0 whatever it finds, so the report warns and never fails the task. It reads Git, not
// a language, so every project gets it.
const newToolsRunner = `  new-tools:
    cmd: anti-slop new-tools --base "$ANTI_SLOP_MERGE_BASE"
    errorformat: ["%f: new-tools: %m"]
`

func init() {
	register(check{name: "new-tools", doc: "new-tools.md", plan: func(stacks port.Stacks) *contribution {
		if stacks.Self == "" {
			return nil
		}
		return &contribution{
			tools:  []tool{{key: antiSlopKey, version: stacks.Self}},
			runner: newToolsRunner,
		}
	}})
}
