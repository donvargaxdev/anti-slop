package command

import (
	"context"
	"errors"
	"fmt"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/domain"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

type CLI struct {
	JSON bool `name:"json" negatable:"" env:"ANTI_SLOP_JSON" help:"Print one JSON object with schema and ok, or problems."`
}

func (CLI) Help() string {
	return "\n    Exit codes: 0 success, 80 usage, 82 project or tool requirement, 100 internal error, 130 interrupted.\n"
}

func (c CLI) Run(ctx context.Context, ui *cli.UI, project port.Project) int {
	if failure := domain.Initialize(ctx, project); failure != nil {
		return ui.Fail(failure, c.JSON)
	}
	if c.JSON {
		ui.JSON(struct {
			Schema int  `json:"schema"`
			OK     bool `json:"ok"`
		}{1, true})
		return 0
	}
	if _, err := fmt.Fprintln(ui.Stdout, "Lint configuration is ready. Review and trust mise.toml, then run mise install --locked."); err != nil {
		return ui.Fail(err, false)
	}
	return 0
}

func Classify(err error) ([]*cli.Problem, bool) {
	var failure port.Failure
	if !errors.As(err, &failure) {
		return nil, false
	}
	switch failure := failure.(type) {
	case port.Unsupported:
		return []*cli.Problem{cli.NewProblem(cli.CodeEnvironment, "init.unsupported",
			"there are no Go, TypeScript or prose files", "Run init in the project directory.")}, true
	case port.Failed:
		return []*cli.Problem{cli.NewProblem(cli.CodeEnvironment, "init.configuration",
			failure.Detail, "Check the project files and any tool error, then run init again.")}, true
	case port.Cancelled:
		return []*cli.Problem{cli.Interrupted()}, true
	}
	return []*cli.Problem{cli.Internal(failure)}, true
}
