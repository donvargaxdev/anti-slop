package command

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"unicode"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/domain"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
)

const rule = "new-tools"
const message = "add a decision record naming the upstream tools considered and why they do not fit"

type CLI struct {
	Base         string `required:"" help:"Git revision to compare with HEAD."`
	DecisionsDir string `name:"decisions-dir" default:"docs/decisions" help:"Repository-relative directory for newly added Markdown decision records."`
	JSON         bool   `negatable:"" env:"ANTI_SLOP_JSON" help:"Print one JSON object."`
}

func (CLI) Help() string {
	return "\nReport new executable scripts and Go main packages under tools/.\n" +
		"A newly added Markdown decision record needs the sections Upstream tools considered and Why they do not fit.\n\n" +
		"    JSON success: {schema, ok, findings: [{file, rule, message}]}\n" +
		"    JSON failure: {schema, ok, problems: [{rule, message, fix, exit}]}\n" +
		"    Exit codes: 0 with or without findings, 80 usage, 82 Git input unavailable, 130 interrupted.\n\n" +
		"    Example: anti-slop new-tools --base HEAD~1\n" +
		"    Issues: https://github.com/donvargaxdev/anti-slop/issues\n"
}

type finding struct {
	File    string `json:"file"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

func (c CLI) Run(ctx context.Context, ui *cli.UI, changes port.Changes) int {
	if c.Base == "" || strings.ContainsAny(c.Base, "\x00\r\n") {
		return ui.Usage(rule, errors.New("--base must name a Git revision"), c.JSON)
	}
	dir := strings.TrimSuffix(c.DecisionsDir, "/")
	repositoryRelative := fs.ValidPath(dir) && dir != "."
	portable := !strings.ContainsRune(dir, '\\') && !strings.ContainsFunc(dir, unicode.IsControl)
	if !repositoryRelative || !portable {
		return ui.Usage(rule, errors.New("--decisions-dir must be a repository-relative directory"), c.JSON)
	}

	paths, failure := domain.Check(ctx, changes, c.Base, dir)
	if failure != nil {
		return ui.Emit(c.JSON, []*cli.Problem{classify(failure)})
	}
	if c.JSON {
		found := make([]finding, 0, len(paths))
		for _, name := range paths {
			found = append(found, finding{name, rule, message})
		}
		ui.JSON(struct {
			Schema   int       `json:"schema"`
			OK       bool      `json:"ok"`
			Findings []finding `json:"findings"`
		}{1, true, found})
		return 0
	}
	for _, name := range paths {
		if strings.ContainsFunc(name, unicode.IsControl) {
			name = strconv.Quote(name)
		}
		if _, err := fmt.Fprintf(ui.Stdout, "%s: %s: %s\n", name, rule, message); err != nil {
			return ui.Fail(err, c.JSON)
		}
	}
	return 0
}

func classify(failure port.Failure) *cli.Problem {
	switch failure.(type) {
	case *port.Cancelled:
		return cli.Interrupted()
	case *port.Unavailable:
		return cli.NewProblem(cli.CodeEnvironment, "new-tools.git-unavailable",
			"the Git commits could not be read", "Run from inside a Git repository and check that --base and HEAD identify available commits.")
	}
	return cli.Internal(fmt.Errorf("unclassified change failure %T", failure))
}
