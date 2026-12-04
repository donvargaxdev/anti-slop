package project

import "github.com/donvargaxdev/anti-slop/internal/slices/init/port"

// goLicensesKey is the mise backend that builds go-licenses from its module. Go's
// checksum database verifies that module as the project's own Go builds it, so init
// writes the pin and the checksum go.sum holds, and adds no check of its own.
const goLicensesKey = "go:github.com/google/go-licenses/v2"

const (
	goLicensesVersion = "2.0.1"
	goLicensesSum     = "h1:ti+9bi5o7DKbeeg5eBb/uZTgsaPNoJaLCh93cRcXsW8="
)

// noticesDirectory is where go-licenses saves the licence text and attribution of the
// dependencies. It is the notices: init merges it into no other file.
const noticesDirectory = "third_party/licenses"

// noticesTask is the one-line mise task that runs the pinned go-licenses directly, with the
// project's own GOROOT. go-licenses tells standard-library packages apart by the GOROOT
// compiled into it, so it fails when the project's Go is not the release mise built it with.
// The module path is the project's own, kept out of the notices, and has been checked to hold
// only the characters of a module path.
func noticesTask(module string) string {
	return "\n[tasks.notices]\n" +
		"description = \"Save the licences of the dependencies to " + noticesDirectory + "\"\n" +
		"run = \"GOROOT=$(go env GOROOT) go-licenses save ./... --save_path " + noticesDirectory + " --force --ignore " + module + "\"\n"
}

func init() {
	register(check{name: "licence-notices", doc: "licence-notices.md", plan: func(stacks port.Stacks) *contribution {
		if stacks.Notices == "" {
			return nil
		}
		return &contribution{
			tools: []tool{{key: goLicensesKey, version: goLicensesVersion,
				built: &builtFrom{"github.com/google/go-licenses/v2", goLicensesSum}}},
			tasks: noticesTask(stacks.Notices),
		}
	}})
}
