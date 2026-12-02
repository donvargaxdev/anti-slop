package project

import (
	"cmp"
	"slices"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// check is one configuration init gives a project beyond its languages' own: the import
// rules, the coverage task, the vulnerability check, the notices. Each lives in a file of
// its own and registers itself there, so adding a check adds files and edits no list that
// another check also edits.
type check struct {
	// name orders the checks, so the files they write do not depend on the order Go
	// initializes the package's files in. It is unique.
	name string
	// plan is what the check gives a project with stacks, nil when it gives none.
	plan func(stacks port.Stacks) *contribution
}

// contribution is what a check needs and writes.
type contribution struct {
	// files are written like every other generated file.
	files map[string][]byte
	// tools are the native tools it pins in mise.toml and mise.lock.
	tools []tool
	// runner is its entry in .reviewdog.yml, whole lines of the runner map.
	runner string
	// runnerAfterGo puts the runner right after the Go runner, ahead of the TypeScript
	// and prose runners, as init has always ordered the import policy's. Without it the
	// runner follows every language's.
	runnerAfterGo bool
	// tasks are its one-line mise tasks, whole tables of mise.toml.
	tasks string
}

var registry []check

// register adds c to the checks init applies. A check's file calls it from its init.
func register(c check) {
	registry = append(registry, c)
}

// contributions are the contributions of every registered check that applies, in the
// order of the checks' names.
func contributions(stacks port.Stacks) []contribution {
	var out []contribution
	for _, c := range slices.SortedFunc(slices.Values(registry), func(a, b check) int {
		return cmp.Compare(a.name, b.name)
	}) {
		if got := c.plan(stacks); got != nil {
			out = append(out, *got)
		}
	}
	return out
}
