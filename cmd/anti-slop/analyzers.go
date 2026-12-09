package main

import (
	"github.com/donvargax/kong"
	"golang.org/x/tools/go/analysis"

	"github.com/donvargaxdev/anti-slop/internal/engine/checking/loader"
	checking "github.com/donvargaxdev/anti-slop/internal/engine/checking/port"
	clockpollrule "github.com/donvargaxdev/anti-slop/internal/rules/clockpoll"
	conditionsrule "github.com/donvargaxdev/anti-slop/internal/rules/conditions"
	funclenrule "github.com/donvargaxdev/anti-slop/internal/rules/funclen"
	recursionrule "github.com/donvargaxdev/anti-slop/internal/rules/recursion"
	suppressionsrule "github.com/donvargaxdev/anti-slop/internal/rules/suppressions"
	analyzer "github.com/donvargaxdev/anti-slop/internal/slices/analyzers/command"
	commentsloader "github.com/donvargaxdev/anti-slop/internal/slices/comments/loader"
	unitslastloader "github.com/donvargaxdev/anti-slop/internal/slices/unitslast/loader"
)

// analyzerRow is an analyzer command: a rule's name, its help, and the checker that serves it.
// A new analyzer is one row here and its page in docs/rules, and nothing in main.go.
type analyzerRow struct {
	// name is what the user types, and what each finding is prefixed with.
	name string
	// help is the line the command list shows.
	help string
	// sentence is what the command's own help says it reports.
	sentence string
	// before is the command the row is listed before, "init" when empty.
	before string
	// checker is the real adapter that runs the rule.
	checker func() checking.Checker
}

// analyzerRows is every analyzer command, in the order the command list shows them.
func analyzerRows() []analyzerRow {
	typed := loader.Checker{}
	syntax := func(rule *analysis.Analyzer) func() checking.Checker {
		return func() checking.Checker { return commentsloader.Checker{Report: commentsloader.ReportSources(rule)} }
	}
	return []analyzerRow{
		{
			name:     "clockpoll",
			help:     "Report tests that poll the wall clock.",
			sentence: "Report test loops that poll the wall clock: a loop condition that reads time.Now, time.Since or time.Until, or a loop that waits on a time.After deadline.",
			checker:  func() checking.Checker { return typed.WithAnalyzer(clockpollrule.Analyzer) },
		},
		{
			name:     "conditions",
			help:     "Report long compound if and for conditions.",
			sentence: "Report if and for conditions with more than two logical operators.",
			checker:  syntax(conditionsrule.Analyzer),
		},
		{
			name:     "recursion",
			help:     "Report direct and short Go recursion cycles.",
			sentence: "Report named functions and methods that call themselves within three calls in the same package.",
			checker:  func() checking.Checker { return typed.WithAnalyzer(recursionrule.Analyzer) },
		},
		{
			name:     "suppressions",
			help:     "Report //nolint comments that suppress the import rules.",
			sentence: "Report the //nolint comments that suppress the import rules.",
			checker:  syntax(suppressionsrule.Analyzer),
		},
		{
			name:     "funclen",
			help:     "Report Go function bodies longer than 70 lines.",
			sentence: "Report Go function bodies longer than 70 lines.",
			checker:  syntax(funclenrule.Analyzer),
		},
		{
			name:     "unitslast",
			help:     "Report Go declarations with a leading unit or qualifier.",
			sentence: "Report Go declarations with a leading unit or qualifier.",
			before:   "version",
			checker:  func() checking.Checker { return unitslastloader.Checker{} },
		},
	}
}

// analyzerCommands makes a fresh command for each row, by name, which kong fills in a parse.
func analyzerCommands(rows []analyzerRow) map[string]*analyzer.CLI {
	commands := make(map[string]*analyzer.CLI, len(rows))
	for _, row := range rows {
		commands[row.name] = analyzer.New(row.name, row.sentence)
	}
	return commands
}

// analyzerOptions registers each row with kong, and lists the rows where each says.
func analyzerOptions(rows []analyzerRow, commands map[string]*analyzer.CLI) []kong.Option {
	options := make([]kong.Option, 0, len(rows)+1)
	for _, row := range rows {
		options = append(options, kong.DynamicCommand(row.name, row.help, "", commands[row.name]))
	}
	return append(options, kong.PostBuild(func(k *kong.Kong) error {
		k.Model.Children = listed(k.Model.Children, rows)
		return nil
	}))
}

// listed is children with each row's command moved before the one its row names, so the
// commands appear in the order a row says and not after every command of commandLine.
func listed(children []*kong.Node, rows []analyzerRow) []*kong.Node {
	byName := map[string]*kong.Node{}
	for _, child := range children {
		byName[child.Name] = child
	}
	isRow := map[string]bool{}
	for _, row := range rows {
		isRow[row.name] = true
	}
	var ordered []*kong.Node
	place := func(before string) {
		for _, row := range rows {
			if before == row.before || (row.before == "" && before == "init") {
				ordered = append(ordered, byName[row.name])
			}
		}
	}
	for _, child := range children {
		if isRow[child.Name] {
			continue
		}
		place(child.Name)
		ordered = append(ordered, child)
	}
	return ordered
}
