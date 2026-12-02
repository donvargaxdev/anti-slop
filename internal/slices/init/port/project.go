package port

import (
	"context"
	"strings"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

type Stacks struct {
	Go, TypeScript, Prose bool
	// Layers is set for a project with a go.mod and nil for any other, which
	// gets no import rules. Its components are empty until the project
	// declares a role or a slice.
	Layers *rolesport.Layers
	// Floors is set for a project with a go.mod and nil for any other, which
	// gets no coverage floors. Its groups are empty until the project
	// declares a role or a slice, and the floors then only report.
	Floors *rolesport.Floors
	// Vulncheck is set for a project with a go.mod and false for any other,
	// which gets no vulnerability check.
	Vulncheck bool
	// Notices is the module path of a project with a go.mod, which gets the
	// notices task, and "" for any other.
	Notices string
}

// LayerFile is the import policy init writes from the declared roles. It is
// wholly init's: a later init replaces it when the roles change, and removes it
// when they no longer give any rule, but only while it begins with LayerHeader,
// so a file someone else wrote is refused when there are rules to write, and
// left alone when there are none.
const LayerFile = ".anti-slop/go-arch-lint.yml"

// FloorFile lists the packages the coverage floors hold, one pattern a line,
// for the check to say which of them it found. It is init's in the way LayerFile
// is: replaced or removed as the roles change while it begins with LayerHeader.
const FloorFile = ".anti-slop/coverage-floors.txt"

// CoverageFile is the configuration of the coverage tool. It is the project's
// own: on disk init merges its floors into the settings the file already has
// and never replaces it.
const CoverageFile = ".testcoverage.yml"

// CoverageHeader begins a CoverageFile that init created. An in-memory project
// replaces such a file as a whole; a project on disk merges into it like any other.
const CoverageHeader = "# Written by anti-slop init. The floors of the roles in anti-slop.yaml are its overrides,\n" +
	"# marked as its own; the rest is yours and init keeps it.\n"

// LayerHeader is the first line of a LayerFile or a FloorFile that init wrote.
const LayerHeader = "# Written by anti-slop init from the roles in anti-slop.yaml. Edit them there.\n"

// Regenerable is whether init may replace the existing file called name,
// holding existing, with a newer generated one.
func Regenerable(name string, existing []byte) bool {
	switch name {
	case LayerFile, FloorFile:
		return strings.HasPrefix(string(existing), LayerHeader)
	case CoverageFile:
		return strings.HasPrefix(string(existing), CoverageHeader)
	}
	return false
}

type Project interface {
	Visit(ctx context.Context, visit func(name string) bool) Failure
	Configure(ctx context.Context, stacks Stacks) Failure
	// GoMod is the contents of go.mod in the project's root, nil when it has none.
	GoMod(ctx context.Context) ([]byte, Failure)
	// Packages lists the directories that hold Go files, from the project's
	// root, sorted, written with "/" and "." for the root itself. It skips
	// the directories SkipDirectory names.
	Packages(ctx context.Context) ([]string, Failure)
	// RoleStore is where the project keeps its role configuration.
	RoleStore() rolesport.Store
}

func SkipDirectory(name string) bool {
	switch name {
	case ".git", ".anti-slop", ".mise", "node_modules", "vendor":
		return true
	}
	return false
}

//sumtype:decl
type Failure interface {
	error
	projectFailure()
}

type Unsupported struct{}

func (Unsupported) Error() string   { return "no Go, TypeScript or prose files" }
func (Unsupported) projectFailure() {}

// Invalid is returned when what the user gave, such as a role declaration, is
// wrong, whatever the project holds.
type Invalid struct{ Problems []string }

func (i Invalid) Error() string { return strings.Join(i.Problems, "; ") }
func (Invalid) projectFailure() {}

type Failed struct{ Detail string }

func (f Failed) Error() string { return f.Detail }
func (Failed) projectFailure() {}

type Cancelled struct{}

func (Cancelled) Error() string   { return "interrupted" }
func (Cancelled) projectFailure() {}
