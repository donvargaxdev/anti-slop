package domain

import (
	"context"
	"slices"
	"strings"

	roles "github.com/donvargaxdev/anti-slop/internal/engine/roles/domain"
	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// Request is what the user asked of init beyond the project's own files.
type Request struct {
	// Roles are the --roles values, each role=glob[,glob...].
	Roles []string
}

// Package is one Go package directory and the role and feature it was given. The
// feature is reported as its slice, the name init's output has used.
type Package struct {
	Dir   string
	Role  string
	Slice string
}

// Report is what init found about the roles. Without Go source it is empty.
type Report struct {
	Go       bool
	Declared bool
	// Imports is whether init wrote the import rules of the declared roles:
	// the project has a go.mod and a package with a role or an owner.
	Imports bool
	// Coverage is whether init wrote the coverage task: the project has a go.mod,
	// whatever roles it declares.
	Coverage bool
	// Vulncheck is whether init wrote the vulnerability check: the project has
	// a go.mod, whatever roles it declares.
	Vulncheck bool
	// Notices is whether init wrote the notices task: the project has a go.mod
	// that names a module path.
	Notices  bool
	Packages []Package
	// TypeScript is whether init found TypeScript source and no Go, so that the declaration,
	// Declared, and Imports, whether init wrote import restrictions, are the TypeScript
	// roles'. It lists no packages.
	TypeScript bool
}

// Run writes the project's lint configuration and, for Go, its role
// configuration. A role is only what a --roles value or the existing
// configuration declares: nothing is guessed from a directory's name. The
// existing configuration is read first and kept, so a failure leaves the
// project untouched, and what the values name replaces the same name there.
func Run(ctx context.Context, project port.Project, request Request) (Report, port.Failure) {
	store := project.RoleStore()
	declared, problems := roles.ParseFlags(request.Roles)
	if len(problems) > 0 {
		return Report{}, port.Invalid{Problems: problems}
	}
	stacks, failure := detect(ctx, project)
	if failure != nil {
		return Report{}, failure
	}
	if !stacks.Go {
		if len(request.Roles) > 0 && !stacks.TypeScript {
			return Report{}, port.Invalid{Problems: []string{"--roles needs Go source files in the project, or TypeScript source files in one with no Go"}}
		}
		return configureWithoutGo(ctx, project, stacks, declared)
	}
	base, _, failure := loadRoles(ctx, store)
	if failure != nil {
		return Report{}, failure
	}
	gomod, failure := project.GoMod(ctx)
	if failure != nil {
		return Report{}, failure
	}
	merged := roles.Merge(base, modulePath(gomod), declared)
	if problems := roles.Validate(merged); len(problems) > 0 {
		return Report{}, port.Invalid{Problems: problems}
	}
	dirs, failure := project.Packages(ctx)
	if failure != nil {
		return Report{}, failure
	}
	stacks.Hooks = &port.Hooks{}
	stacks.GoModule = gomod != nil
	stacks.DocCaps = docCaps(merged)
	var layers rolesport.Layers
	if gomod != nil {
		dirs = withoutNotices(dirs)
		layers = roles.Layering(merged, dirs)
		layers.Globs = roles.Globs(merged)
		stacks.Layers = &layers
		stacks.Coverage = true
		stacks.Vulncheck = true
		stacks.Notices = noticesModule(modulePath(gomod))
	}
	if stacks.TypeScript {
		layers.Boundaries, failure = boundaries(ctx, project, stacks, merged)
		if failure != nil {
			return Report{}, failure
		}
		if stacks.Layers == nil && len(layers.Boundaries) > 0 {
			layers.BoundariesOnly = true
			stacks.Layers = &layers
		}
	}
	if failure := project.Configure(ctx, stacks); failure != nil {
		return Report{}, failure
	}
	if failure := store.Save(ctx, merged); failure != nil {
		return Report{}, roleFailure(failure)
	}
	report := Report{Go: true, Declared: roles.Declared(merged), Imports: len(layers.Components) > 0, Coverage: stacks.Coverage, Vulncheck: stacks.Vulncheck, Notices: stacks.Notices != ""}
	for _, dir := range dirs {
		a := roles.Assign(merged, dir)
		report.Packages = append(report.Packages, Package{Dir: dir, Role: a.Role, Slice: a.Slice})
	}
	return report, nil
}

// configureWithoutGo writes the configuration of a project with no Go source. It has document
// caps, which anti-slop.yaml holds for every project, and TypeScript roles when it has
// TypeScript source: the roles declared, which replace those of the same name in the file.
func configureWithoutGo(ctx context.Context, project port.Project, stacks port.Stacks, declared rolesport.Go) (Report, port.Failure) {
	store := project.RoleStore()
	base, _, failure := loadRoles(ctx, store)
	if failure != nil {
		return Report{}, failure
	}
	merged := roles.Merge(base, "", rolesport.Go{})
	if stacks.TypeScript {
		merged = roles.MergeTypeScript(base, declared)
	}
	if problems := roles.Validate(merged); len(problems) > 0 {
		return Report{}, port.Invalid{Problems: problems}
	}
	stacks.Hooks = &port.Hooks{}
	stacks.DocCaps = docCaps(merged)
	var layers rolesport.Layers
	if stacks.TypeScript {
		layers.Boundaries, failure = boundaries(ctx, project, stacks, merged)
		if failure != nil {
			return Report{}, failure
		}
		if len(layers.Boundaries) > 0 {
			layers.BoundariesOnly = true
			stacks.Layers = &layers
		}
	}
	if failure := project.Configure(ctx, stacks); failure != nil {
		return Report{}, failure
	}
	if failure := store.Save(ctx, merged); failure != nil {
		return Report{}, roleFailure(failure)
	}
	return Report{TypeScript: stacks.TypeScript, Declared: roles.DeclaredTypeScript(merged), Imports: len(layers.Boundaries) > 0}, nil
}

// boundaries are the TypeScript import restrictions of the roles in c, none for a project
// with no TypeScript or no declared role. It reads the project's package.json files only when
// there is a role to judge by them.
func boundaries(ctx context.Context, project port.Project, stacks port.Stacks, c rolesport.Config) ([]rolesport.Boundary, port.Failure) {
	if !stacks.TypeScript || !roles.DeclaredTypeScript(c) {
		return nil, nil
	}
	manifests, failure := project.Manifests(ctx)
	if failure != nil {
		return nil, failure
	}
	return roles.Boundaries(c, manifests), nil
}

// docCaps are the caps the configuration holds, sorted by path.
func docCaps(c rolesport.Config) *port.DocCaps {
	caps := &port.DocCaps{}
	for _, limit := range roles.SortedDocCaps(c) {
		caps.List = append(caps.List, port.DocCap{Path: limit.Path, Max: limit.Max})
	}
	return caps
}

func loadRoles(ctx context.Context, store rolesport.Store) (rolesport.Config, bool, port.Failure) {
	c, has, failure := store.Load(ctx)
	if failure != nil {
		return rolesport.Config{}, false, roleFailure(failure)
	}
	return c, has, nil
}

// roleFailure keeps an interrupt an interrupt and words every other failure of
// the role store for the user by its message.
func roleFailure(failure rolesport.Failure) port.Failure {
	if _, interrupted := failure.(rolesport.Cancelled); interrupted {
		return port.Cancelled{}
	}
	return port.Failed{Detail: failure.Error()}
}

// modulePath is the module go.mod names, "" when it names none.
func modulePath(gomod []byte) string {
	for line := range strings.Lines(string(gomod)) {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "module" {
			continue
		}
		return strings.Trim(fields[1], "\"`")
	}
	return ""
}

// noticesModule is path when the notices task can name it safely and "" otherwise.
// The task runs in a shell and go.mod is input, so only the characters of a valid
// module path are let through.
func noticesModule(path string) string {
	if path == "" || strings.HasPrefix(path, "-") {
		return ""
	}
	for _, r := range path {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune("-._~/", r):
		default:
			return ""
		}
	}
	return path
}

func Initialize(ctx context.Context, project port.Project) port.Failure {
	stacks, failure := detect(ctx, project)
	if failure != nil {
		return failure
	}
	gomod, failure := project.GoMod(ctx)
	if failure != nil {
		return failure
	}
	stacks.Hooks = &port.Hooks{}
	stacks.GoModule = stacks.Go && gomod != nil
	return project.Configure(ctx, stacks)
}

func detect(ctx context.Context, project port.Project) (port.Stacks, port.Failure) {
	var stacks port.Stacks
	failure := project.Visit(ctx, func(name string) bool {
		dot := strings.LastIndexByte(name, '.')
		if dot < 0 {
			return true
		}
		switch strings.ToLower(name[dot:]) {
		case ".go":
			stacks.Go = true
		case ".ts", ".tsx", ".mts", ".cts":
			stacks.TypeScript = true
		case ".md", ".markdown", ".mdx", ".rst", ".adoc", ".asciidoc", ".txt":
			stacks.Prose = true
		}
		return !stacks.Go || !stacks.TypeScript || !stacks.Prose
	})
	if failure != nil {
		return stacks, failure
	}
	if ctx.Err() != nil {
		return stacks, port.Cancelled{}
	}
	if stacks == (port.Stacks{}) {
		return stacks, port.Unsupported{}
	}
	return stacks, nil
}

// noticesFolder is where the notices task of a Go project copies the sources of the
// dependencies it saves licences for. They are not the project's packages.
const noticesFolder = "third_party/licenses"

// withoutNotices is dirs without the notices folder and what is under it.
func withoutNotices(dirs []string) []string {
	return slices.DeleteFunc(slices.Clone(dirs), func(dir string) bool {
		return dir == noticesFolder || strings.HasPrefix(dir, noticesFolder+"/")
	})
}
