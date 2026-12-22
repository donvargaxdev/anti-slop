// Package port defines where the role configuration is kept.
package port

import (
	"context"
	"strings"
)

// File is the configuration's name, in the project's root.
const File = "anti-slop.yaml"

// Store reads and writes the project's role configuration. ctx carries only
// cancellation and a deadline, never a value.
type Store interface {
	// Load is the configuration the project has and whether it has one. A file
	// that cannot be read as the format allows, or that holds a value the
	// format refuses, is an Invalid failure naming every problem.
	Load(ctx context.Context) (Config, bool, Failure)
	// Save keeps c as the project's configuration. Saving what Load returned
	// changes nothing, comments included.
	Save(ctx context.Context, c Config) Failure
}

// Failure is why a Store could not do what it was asked.
//
//sumtype:decl
type Failure interface {
	error
	storeFailure()
}

// Invalid is returned when the configuration is not one the format allows.
type Invalid struct{ Problems []string }

func (Invalid) storeFailure() {}
func (i Invalid) Error() string {
	return File + " is invalid: " + strings.Join(i.Problems, "; ")
}

// Failed is returned when the configuration could not be read or written.
type Failed struct{ Detail string }

func (Failed) storeFailure()   {}
func (f Failed) Error() string { return f.Detail }

// Cancelled is returned when the context was done first.
type Cancelled struct{}

func (Cancelled) storeFailure() {}
func (Cancelled) Error() string { return "interrupted" }

// Version is the configuration format's version.
const Version = 1

// Role is a role and the globs of the package directories it holds.
type Role struct {
	Name  string
	Paths []string
}

// Slice is a named feature, one use case, and the globs of the package
// directories it owns.
type Slice struct {
	Name  string
	Paths []string
}

// Go is what the configuration says about the project's Go code.
type Go struct {
	Module string
	Roles  []Role
	Slices []Slice
	// CoreImports are the third-party packages, as import paths, that core's code
	// may import besides core and the standard library. CoreTestImports are the
	// ones core's tests may import too.
	CoreImports     []string
	CoreTestImports []string
}

// TypeScript is what the configuration says about the project's TypeScript code. Its roles
// and features are globs of file paths from the project's root, and its two import lists name
// npm packages.
type TypeScript struct {
	Roles  []Role
	Slices []Slice
	// CoreImports are the npm packages that core's code may import besides core and the
	// platform's own modules. CoreTestImports are the ones core's tests may import too.
	CoreImports     []string
	CoreTestImports []string
}

// Config is the whole configuration. The domain package judges it.
type Config struct {
	Version    int
	Go         Go
	TypeScript TypeScript
	// Renamed is whether the file spelled a role or the features list with a name
	// the format has since renamed (domain, cmd, slices). Load reads the new
	// names; Save writes them back when Renamed is set, and changes nothing for a
	// file that already agrees.
	Renamed bool
	// DocCaps maps the path of a document to the most characters it may hold. Nil
	// when the file has no doc_caps key, which init fills with its defaults; empty
	// when the project capped nothing.
	DocCaps map[string]int
}

// Component is a group of package directories that share a role and an owner:
// the packages of one role that one feature owns, or the unowned ones. A check
// that judges imports reads the components, never the globs they came from.
type Component struct {
	// Name is the role for its unowned packages ("core", "features", "adapters",
	// "entry"), "feature-<name>" or "adapters-<name>" for those a feature owns,
	// and "unassigned" for packages no role names.
	Name string
	// Dirs are the package directories, from the project's root, sorted.
	Dirs []string
	// MayImport names the components these packages may import, itself
	// included. Every project package of another component is forbidden,
	// except where Any is set.
	MayImport []string
	// Any is whether the packages may import every package of the project.
	Any bool
	// AnyVendor is whether the packages may import any third-party package.
	// Without it they may import only the Vendors CanUse names, besides the
	// project and the standard library.
	AnyVendor bool
	// CanUse names the Vendors these packages may import.
	CanUse []string
}

// Vendor names the third-party packages, as import path globs, that core may
// import.
type Vendor struct {
	Name  string
	Paths []string
}

// Layers is the import policy of a project's declared roles, and the globs those
// roles and features were declared with, for a check that holds a rule for
// each declared package rather than for the packages that exist today.
type Layers struct {
	Components []Component
	Vendors    []Vendor
	// Globs are every glob of the declared roles, then of the features, in the order
	// declared and without repeats. Empty until a role or a feature is declared.
	Globs []string
	// Boundaries are the TypeScript import restrictions, from the lowest priority to the
	// highest. Empty until the project declares a TypeScript role or feature.
	Boundaries []Boundary
	// BoundariesOnly is set for a project with no go.mod, which has TypeScript boundaries
	// and no Go import rules.
	BoundariesOnly bool
}

// Manifest is what a package.json of the project says: the folder it is in, from the project's
// root with "/" and "." for the root itself, the package's name, "" for none, and the names of
// every package it depends on, whatever the kind of dependency, sorted and each once.
type Manifest struct {
	Dir          string
	Name         string
	Dependencies []string
}

// Restriction is one reason imports are refused: the exact module names and the gitignore-style
// patterns, which Oxlint's no-restricted-imports reads, that a message explains.
type Restriction struct {
	Message  string
	Names    []string
	Patterns []string
}

// Boundary is the import restrictions for the files its globs name, from the project's root.
// A file that several boundaries name has the last one's.
type Boundary struct {
	Files        []string
	Restrictions []Restriction
}
