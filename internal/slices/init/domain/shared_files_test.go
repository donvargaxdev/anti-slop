package domain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// why is the header every test of this file carries, so a failure says what was decided and
// why, not only what changed.
const why = `
Decision (2026-12-01, issue #52, enforced by issue #61): adding a check touches no shared file.
A check registers itself from files of its own: its plan, its hook commands and its file in
docs/init-checks. The rejected alternative was a per-check list in a shared file (a constant in
the init port, a command in the domain's hook list, a section in docs/init.md),
which made every two init changes conflict. A decision that is not enforced regresses, as this
one did a pull request later.

If your change adds a check, move what you added into the check's own files (see
docs/init-checks/README.md). If it changes init itself, and not one check, update this test with
the change and say why in the commit.
`

func read(t *testing.T, elem ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{"..", "..", "..", ".."}, elem...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// parse is the Go files of dir, tests aside, by the name of each.
func parse(t *testing.T, dir string) map[string]*ast.File {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]*ast.File)
	for _, name := range paths {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(name)] = file
	}
	return files
}

// surface are the exported identifiers a package declares at its top level: constants,
// variables, types, functions and methods, and the exported fields of a struct and methods of
// an interface, written Type.Name.
func surface(files map[string]*ast.File) []string {
	var out []string
	for _, file := range files {
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				out = append(out, funcName(decl))
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					out = append(out, specNames(spec)...)
				}
			}
		}
	}
	out = slices.DeleteFunc(out, func(name string) bool { return name == "" })
	slices.Sort(out)
	return slices.Compact(out)
}

func funcName(decl *ast.FuncDecl) string {
	if !decl.Name.IsExported() {
		return ""
	}
	if decl.Recv == nil {
		return decl.Name.Name
	}
	return receiver(decl.Recv.List[0].Type) + "." + decl.Name.Name
}

func receiver(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.StarExpr:
		return receiver(expr.X)
	case *ast.Ident:
		return expr.Name
	}
	return "?"
}

func specNames(spec ast.Spec) []string {
	var out []string
	switch spec := spec.(type) {
	case *ast.ValueSpec:
		for _, name := range spec.Names {
			if name.IsExported() {
				out = append(out, name.Name)
			}
		}
	case *ast.TypeSpec:
		if !spec.Name.IsExported() {
			return nil
		}
		out = append(out, spec.Name.Name)
		var members *ast.FieldList
		switch typ := spec.Type.(type) {
		case *ast.StructType:
			members = typ.Fields
		case *ast.InterfaceType:
			members = typ.Methods
		}
		if members == nil {
			return out
		}
		for _, field := range members.List {
			for _, name := range field.Names {
				if name.IsExported() {
					out = append(out, spec.Name.Name+"."+name.Name)
				}
			}
		}
	}
	return out
}

// fixedPortSurface is every exported identifier of the init port. It is the whole list: an
// identifier only one check uses does not belong here.
var fixedPortSurface = []string{
	// What a project is, and the failures init reports.
	"Cancelled", "Cancelled.Error",
	"Failed", "Failed.Detail", "Failed.Error",
	"Failure",
	"Invalid", "Invalid.Error", "Invalid.Problems",
	"Unsupported", "Unsupported.Error",
	"Project", "Project.Configure", "Project.GoMod", "Project.Packages", "Project.RoleStore", "Project.Visit",
	"SkipDirectory",
	// What init detects. Layers, Coverage, Vulncheck, Notices and Self were each one check's before the rule; they
	// stay, and no field is added for a check: it reads what it needs from the project.
	"Stacks", "Stacks.Go", "Stacks.TypeScript", "Stacks.Prose", "Stacks.GoModule",
	"Stacks.Layers", "Stacks.Coverage", "Stacks.Vulncheck", "Stacks.Notices", "Stacks.Self",
	// The document caps init reads from anti-slop.yaml for every project, as it reads the roles.
	"Stacks.DocCaps", "DocCaps", "DocCaps.List", "DocCap", "DocCap.Path", "DocCap.Max",
	// The Git hooks file and the two hooks init owns; the commands in them are the checks'.
	"Stacks.Hooks", "Hooks", "Hooks.PreCommit", "Hooks.PrePush", "HooksFile", "PreCommitHook", "PrePushHook",
	// The import policy file, which the roles write and init may replace.
	"LayerFile", "LayerHeader", "Regenerable",
	// The lock sidecars an earlier init wrote, which the project's mise.lock tells from its edits.
	"LockedSidecar",
	// The Vale configuration, which follows the document caps and which init may replace as well.
	"ValeFile", "ValeHeader",
}

func TestInitPortSurfaceIsFixed(t *testing.T) {
	got := surface(parse(t, filepath.Join("..", "port")))
	want := slices.Sorted(slices.Values(fixedPortSurface))
	for _, name := range got {
		if !slices.Contains(want, name) {
			t.Errorf("the init port declares %s, which is not in the fixed list.\n%s", name, why)
		}
	}
	for _, name := range want {
		if !slices.Contains(got, name) {
			t.Errorf("the init port no longer declares %s, which the fixed list holds; take it off the list.\n%s", name, why)
		}
	}
}

// portNamesTheDomainMay are the identifiers of the init port the domain names: the port, what
// init detects and the failures it reports. A constant or function that belongs to one check
// is not among them.
var portNamesTheDomainMay = []string{"Project", "Stacks", "Failure", "Hooks", "Invalid", "Cancelled", "Unsupported", "Failed", "DocCaps", "DocCap"}

// headingsOfInitDoc are the sections docs/init.md holds. The section of a check is its file in
// docs/init-checks. Merging into a project's own golangci-lint or mise configuration is init
// itself, not a check: it is not registered and writes no file of a check's own, so it keeps its
// section here.
var headingsOfInitDoc = []string{"An existing golangci-lint configuration", "An existing mise configuration", "Local lint and pre-commit", "GitHub pull requests", "Verify the executable fixtures"}

func TestInitSharedFilesNameNoCheck(t *testing.T) {
	t.Run("the domain names no check's values", func(t *testing.T) {
		for name, file := range parse(t, ".") {
			ast.Inspect(file, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "port" && selector.Sel.IsExported() &&
					!slices.Contains(portNamesTheDomainMay, selector.Sel.Name) {
					t.Errorf("domain/%s names port.%s, a value of one check.\n%s", name, selector.Sel.Name, why)
				}
				return true
			})
		}
	})
	t.Run("docs/init.md has no section for a check", func(t *testing.T) {
		fenced := false
		for line := range strings.Lines(read(t, "docs", "init.md")) {
			line = strings.TrimRight(line, "\r\n")
			if strings.HasPrefix(line, "```") {
				fenced = !fenced
			}
			title, heading := strings.CutPrefix(line, "## ")
			if !fenced && heading && !slices.Contains(headingsOfInitDoc, title) {
				t.Errorf("docs/init.md has the section %q. A check's section is its file in docs/init-checks.\n%s", title, why)
			}
		}
	})
}
