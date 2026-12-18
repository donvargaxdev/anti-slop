package project

import (
	"cmp"
	"slices"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// check is one configuration init gives a project beyond its languages' own: the import
// rules, the coverage task, the vulnerability check, the notices, the secret scan. Each lives
// in a file of its own and registers itself there, so adding a check adds files and edits no
// list that another check also edits: not this registry, not the init port, not the domain,
// and not docs/init.md.
type check struct {
	// name orders the checks, so the files they write do not depend on the order Go
	// initializes the package's files in. It is unique.
	name string
	// doc is the name of the check's file in docs/init-checks: its start and test lines and
	// its section of the documentation. Every check has one.
	doc string
	// plan is what the check gives a project with stacks, nil when it gives none.
	plan func(stacks port.Stacks) *contribution
}

// hookStage orders the commands of one Git event. The checks' names do not: a check
// says what its command does, and the stage puts it where it can do it.
type hookStage int

const (
	// hookRewrite commands may change the files about to be committed, so they run first.
	hookRewrite hookStage = iota
	// hookInspect commands only read what is about to be committed or pushed, so they see
	// what the rewrites left.
	hookInspect
)

// hookCommand is one command of a Git hook.
type hookCommand struct {
	stage   hookStage
	command string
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
	// valeSections are its sections of .vale.ini, whole lines, each after a blank line.
	// A file in a section of its own takes that section's styles instead of the prose
	// section's.
	valeSections string
	// tasks are its one-line mise tasks, whole tables of mise.toml.
	tasks string
	// preCommit and prePush are its commands in the Git hooks, run in the order of their
	// stages and, within a stage, of the checks' names.
	preCommit, prePush []hookCommand
}

var registry []check

// register adds c to the checks init applies. A check's file calls it from its init.
func register(c check) {
	registry = append(registry, c)
}

func sorted() []check {
	return slices.SortedFunc(slices.Values(registry), func(a, b check) int {
		return cmp.Compare(a.name, b.name)
	})
}

// contributions are the contributions of every registered check that applies, in the
// order of the checks' names.
func contributions(stacks port.Stacks) []contribution {
	var out []contribution
	for _, c := range sorted() {
		if got := c.plan(stacks); got != nil {
			out = append(out, *got)
		}
	}
	return out
}

// hooksOf are the hooks of a project whose stacks ask for them, with the commands the
// applicable checks contribute, and nil for a project that has none.
func hooksOf(stacks port.Stacks) *port.Hooks {
	if stacks.Hooks == nil {
		return nil
	}
	var commit, push []hookCommand
	for _, c := range contributions(stacks) {
		commit = append(commit, c.preCommit...)
		push = append(push, c.prePush...)
	}
	return &port.Hooks{PreCommit: inOrder(commit), PrePush: inOrder(push)}
}

// inOrder are the commands by stage. The sort is stable, so commands of one stage keep
// the order of their checks.
func inOrder(commands []hookCommand) []string {
	slices.SortStableFunc(commands, func(a, b hookCommand) int {
		return cmp.Compare(a.stage, b.stage)
	})
	var out []string
	for _, c := range commands {
		out = append(out, c.command)
	}
	return out
}

// starters are the files init writes when the project has none and then leaves to the project:
// it replaces none and refuses none, whatever one holds. A check registers its own from its init.
var starters = map[string]bool{}

func registerStarter(name string) {
	starters[name] = true
}
