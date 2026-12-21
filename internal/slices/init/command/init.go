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
	JSON  bool     `name:"json" negatable:"" env:"ANTI_SLOP_JSON" help:"Print one JSON object with schema and ok, or problems."`
	Roles []string `name:"roles" sep:"none" help:"Declare the role of Go package directories, or in a project with TypeScript and no Go of TypeScript files, as role=glob[,glob...], once for each role. The roles are core, features, adapters and entry, and features:name=glob declares the packages a feature owns. The former names domain, slices and cmd still read as core, features and entry, and init writes the new names back. A glob is a directory from the project root: * and ? match inside a directory name and a whole ** segment matches any number of directories. For TypeScript a glob also names a file, such as apps/api/src/server.ts, and a directory holds the files below it. They are saved in anti-slop.yaml, under go or typescript, and a role there is replaced when its name is given again."`
}

func (CLI) Help() string {
	return "\n    Exit codes: 0 success, 80 usage, 82 project or tool requirement, 100 internal error, 130 interrupted.\n"
}

type assignment struct {
	Package string `json:"package"`
	Role    string `json:"role"`
	Slice   string `json:"slice"`
}

type rolesReport struct {
	Declared  bool         `json:"declared"`
	Imports   bool         `json:"imports"`
	Coverage  bool         `json:"coverage"`
	Vulncheck bool         `json:"vulncheck"`
	Notices   bool         `json:"notices"`
	Packages  []assignment `json:"packages"`
}

func (c CLI) Run(ctx context.Context, ui *cli.UI, project port.Project) int {
	report, failure := domain.Run(ctx, project, domain.Request{Roles: c.Roles})
	if failure != nil {
		return ui.Fail(failure, c.JSON)
	}
	if c.JSON {
		return c.printJSON(ui, report)
	}
	return printText(ui, report)
}

func printText(ui *cli.UI, report domain.Report) int {
	if _, err := fmt.Fprintln(ui.Stdout, "Lint configuration is ready. Review and trust mise.toml, then run mise install --locked."); err != nil {
		return ui.Fail(err, false)
	}
	if report.Coverage {
		if _, err := fmt.Fprintln(ui.Stdout, "Coverage: mise run coverage holds each package under a floor in itos-cc.yaml to it and prints the others."); err != nil {
			return ui.Fail(err, false)
		}
	}
	if report.Vulncheck {
		if _, err := fmt.Fprintln(ui.Stdout, "Vulnerability check: the lint task runs the pinned govulncheck over every package."); err != nil {
			return ui.Fail(err, false)
		}
	}
	if report.Notices {
		if _, err := fmt.Fprintln(ui.Stdout, "Licence notices: mise run notices saves the licences of the dependencies to third_party/licenses."); err != nil {
			return ui.Fail(err, false)
		}
	}
	return printRoles(ui, report)
}

func (c CLI) printJSON(ui *cli.UI, report domain.Report) int {
	out := struct {
		Schema int          `json:"schema"`
		OK     bool         `json:"ok"`
		Roles  *rolesReport `json:"roles,omitempty"`
	}{Schema: 1, OK: true}
	if report.Go || report.TypeScript {
		out.Roles = &rolesReport{Declared: report.Declared, Imports: report.Imports, Coverage: report.Coverage, Vulncheck: report.Vulncheck, Notices: report.Notices, Packages: []assignment{}}
		for _, p := range report.Packages {
			out.Roles.Packages = append(out.Roles.Packages, assignment{p.Dir, p.Role, p.Slice})
		}
	}
	ui.JSON(out)
	return 0
}

func printRoles(ui *cli.UI, report domain.Report) int {
	if report.TypeScript {
		return printTypeScriptRoles(ui, report)
	}
	if !report.Go {
		return 0
	}
	if !report.Declared {
		if _, err := fmt.Fprintln(ui.Stdout, "No roles are declared in anti-slop.yaml, so role-based rules only report."); err != nil {
			return ui.Fail(err, false)
		}
		return 0
	}
	if _, err := fmt.Fprintln(ui.Stdout, "Roles declared in anti-slop.yaml, by Go package directory:"); err != nil {
		return ui.Fail(err, false)
	}
	for _, p := range report.Packages {
		if _, err := fmt.Fprintln(ui.Stdout, packageLine(p)); err != nil {
			return ui.Fail(err, false)
		}
	}
	if report.Imports {
		if _, err := fmt.Fprintln(ui.Stdout, "Import rules: "+port.LayerFile+" keeps features, adapters and core to the imports their roles allow."); err != nil {
			return ui.Fail(err, false)
		}
	}
	return 0
}

func packageLine(p domain.Package) string {
	role := p.Role
	if role == "" {
		role = "none"
	}
	line := p.Dir + ": role " + role
	if p.Slice != "" {
		line += ", slice " + p.Slice
	}
	return line
}

func Classify(err error) ([]*cli.Problem, bool) {
	var failure port.Failure
	if !errors.As(err, &failure) {
		return nil, false
	}
	switch failure := failure.(type) {
	case port.Unsupported:
		return []*cli.Problem{cli.NewProblem(cli.CodeEnvironment, "init.unsupported",
			"there are "+failure.Error(), "Run init in the project directory.")}, true
	case port.Invalid:
		problems := make([]*cli.Problem, 0, len(failure.Problems))
		for _, detail := range failure.Problems {
			problems = append(problems, cli.NewProblem(cli.CodeUsage, "init.roles", detail,
				"Write each role as role=glob[,glob...], as anti-slop init --help describes."))
		}
		return problems, true
	case port.Failed:
		return []*cli.Problem{cli.NewProblem(cli.CodeEnvironment, "init.configuration",
			failure.Detail, "Check the project files and any tool error, then run init again.")}, true
	case port.Cancelled:
		return []*cli.Problem{cli.Interrupted()}, true
	}
	return []*cli.Problem{cli.Internal(failure)}, true
}

func printTypeScriptRoles(ui *cli.UI, report domain.Report) int {
	line := "No TypeScript roles are declared in anti-slop.yaml, so there are no import boundaries."
	if report.Declared {
		line = "TypeScript roles declared in anti-slop.yaml. Import boundaries: oxlintrc.json holds them as no-restricted-imports overrides."
	}
	if _, err := fmt.Fprintln(ui.Stdout, line); err != nil {
		return ui.Fail(err, false)
	}
	return 0
}
