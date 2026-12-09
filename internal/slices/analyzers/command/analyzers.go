// Package command implements the analyzer subcommands: start with analyzers.go, the one kong
// struct and Run that every analyzer row of cmd/anti-slop/analyzers.go shares. The rules are
// under internal/rules, and comments, which reads its input in its own way, has its own command.
package command

import (
	"context"
	"errors"
	"fmt"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port"
)

// CLI is one analyzer command: the row gives it its name and the sentence its help opens with.
type CLI struct {
	Patterns []string `arg:"" help:"The packages to check, as go list reads them."`

	name     string
	sentence string
}

// New is the command a row names: name is what the user types and what each finding is
// prefixed with, sentence what its help says it reports.
func New(name, sentence string) *CLI {
	return &CLI{name: name, sentence: sentence}
}

// Help is the command's detailed help.
func (c CLI) Help() string {
	return "\n" + c.sentence + "\n\n" +
		"    Stdout format: path:line:col: " + c.name + ": <reason>\n" +
		"    Exit codes:\n" +
		"      0  success, with or without findings\n" +
		"      80  the command line is wrong\n" +
		"      82  the packages cannot be loaded\n" +
		"      100  an unclassified error\n" +
		"      130  interrupted\n"
}

// Query is what the command asks of its checker.
type Query struct {
	Patterns cli.PackagePatterns
}

// Handler runs a query through the checker that serves the command.
type Handler struct {
	Checker port.Checker
}

// Handle checks the query's patterns.
func (h Handler) Handle(ctx context.Context, q Query) ([]port.Finding, port.CheckFailure) {
	return h.Checker.Check(ctx, q.Patterns.List())
}

// Run prints each finding on its own line and exits 0, since a rule only reports.
func (c CLI) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	patterns, err := cli.NewPackagePatterns(c.name, c.Patterns)
	if err != nil {
		return ui.Fail(err, false)
	}
	found, failure := h.Handle(ctx, Query{Patterns: patterns})
	if failure != nil {
		return ui.Fail(failure, false)
	}
	for _, f := range found {
		_, _ = fmt.Fprintln(ui.Stdout, f)
	}
	return 0
}

// Classify maps checker failures to the command's problems.
func (c CLI) Classify(err error) ([]*cli.Problem, bool) {
	var failure port.CheckFailure
	if !errors.As(err, &failure) {
		return nil, false
	}
	switch e := failure.(type) {
	case *port.Failed:
		return []*cli.Problem{cli.NewProblem(cli.CodeEnvironment, c.name+".check-failed",
			"the packages cannot be loaded: "+e.Reason,
			"Check the patterns and that the packages build, then run it again.")}, true
	case *port.Cancelled:
		return []*cli.Problem{cli.Interrupted()}, true
	}
	return []*cli.Problem{cli.Internal(failure)}, true
}
