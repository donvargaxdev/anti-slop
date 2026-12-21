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
	// Coverage is set for a project with a go.mod and false for any other,
	// which gets no coverage task.
	Coverage bool
	// Vulncheck is set for a project with a go.mod and false for any other,
	// which gets no vulnerability check.
	Vulncheck bool
	// Hooks is set by init for every project, whatever it holds; nil writes no hooks
	// file. It carries no commands from init: the project adapter fills them in from
	// the checks it applies.
	Hooks *Hooks
	// GoModule is set for a project with Go source and a go.mod, and false for any
	// other.
	GoModule bool
	// Notices is the module path of a project with a go.mod, which gets the
	// notices task, and "" for any other.
	Notices string
	// Self is the version of anti-slop that init pins for the new-tools report, which
	// every project gets, and "" when the running binary knows no version to pin.
	Self string
	// DocCaps are the size caps of the documents, from anti-slop.yaml. Nil for a project
	// whose configuration is not read, as in Initialize, which writes none.
	DocCaps *DocCaps
}

// DocCap is the most characters one document may hold, which is its size in bytes for ASCII
// text.
type DocCap struct {
	Path string
	Max  int
}

// DocCaps are the caps of a project, sorted by path. They may be none.
type DocCaps struct{ List []DocCap }

// Hooks are the commands init registers for the Git events it owns. Each check
// that needs one adds its own; a project that adds none still gets both events,
// and the hooks then do nothing.
type Hooks struct {
	PreCommit, PrePush []string
}

// HooksFile is the tracked file of named Git configuration hooks, which the
// local Git configuration includes. Init owns the two hooks it names and keeps
// every other setting of an existing file.
const HooksFile = ".anti-slop/hooks.gitconfig"

// The names of the two hooks init owns in HooksFile, one for each Git event.
const (
	PreCommitHook = "anti-slop-pre-commit"
	PrePushHook   = "anti-slop-pre-push"
)

// LayerFile is the import policy init writes from the declared roles. It is
// wholly init's: a later init replaces it when the roles change, and removes it
// when they no longer give any rule, but only while it still begins with init's
// header, so a file someone else wrote is refused when there are rules to write,
// and left alone when there are none.
const LayerFile = ".anti-slop/go-arch-lint.yml"

// LayerHeader is the first line of a LayerFile that init wrote.
const LayerHeader = "# Written by anti-slop init from the roles in anti-slop.yaml. Edit them there.\n"

// ValeFile is the Vale configuration init writes for prose. Like LayerFile it follows the
// project's document caps, so a later init replaces it, but only while it still begins with
// init's header.
const ValeFile = ".vale.ini"

// ValeHeader is the first line of a ValeFile that init wrote.
const ValeHeader = "# Written by anti-slop init from the doc_caps in anti-slop.yaml. Edit them there.\n"

// headerMark is what the first line of a file init wrote whole names.
const headerMark = "anti-slop init"

// Regenerable is whether init may replace a file holding existing with a newer generated
// one: init wrote it whole and the project has not taken it since. Init starts each such
// file with a header, a first line that names it, in the comment syntax of the file;
// deleting the header makes the file the project's. Each file's header lives beside the
// code that writes it, so this knows only what every header says, whatever the file's name.
//
// itos-cc.yaml, the Git hooks and the golangci-lint files are not replaced this way: init
// merges into them and keeps what is not init's, which no adapter does by replacing the
// file.
func Regenerable(_ string, existing []byte) bool {
	first, _, _ := strings.Cut(string(existing), "\n")
	return strings.Contains(first, headerMark)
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
	// Manifests lists the package.json files of the project, sorted by folder. It skips the
	// directories SkipDirectory names. A file that is not JSON, or names a dependency that
	// is no npm package name, is a Failed failure naming it.
	Manifests(ctx context.Context) ([]rolesport.Manifest, Failure)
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
