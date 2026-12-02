package project

import (
	_ "embed"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// coverageTask is the one-line mise task of go test's coverage report.
//
//go:embed templates/coverage.toml
var coverageTask string

func init() {
	register(check{name: "coverage", doc: "coverage.md", plan: func(stacks port.Stacks) *contribution {
		if !stacks.Coverage {
			return nil
		}
		return &contribution{tasks: coverageTask}
	}})
}
