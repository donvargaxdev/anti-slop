package port

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"path"
	"regexp"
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

// lockedGraph is the entry of a mise.lock that pins the aube graph in a folder under
// .mise/locks/ by its digest.
var lockedGraph = regexp.MustCompile(`(?m)^aube = \{ path = "([^"]+)", digest = "(sha256:[0-9a-f]+)" \}\r?$`)

// LockedSidecar is whether the lock sidecar called name, which holds existing, is one an
// earlier init wrote and the project has not edited since. The aube graph and the package.json
// beside it have no header, so the project's own mise.lock tells them apart: it pins the
// folder's graph by its digest. A graph that still has that digest is as the lock tool wrote
// it, and the package.json beside it goes with it. project reads a file of the project and
// says whether it has one.
func LockedSidecar(name string, existing []byte, project func(name string) ([]byte, bool)) bool {
	folder := path.Dir(name)
	if path.Dir(path.Dir(folder)) != ".mise/locks" {
		return false
	}
	graph := existing
	switch path.Base(name) {
	case "aube-lock.yaml":
	case "package.json":
		var ok bool
		if graph, ok = project(folder + "/aube-lock.yaml"); !ok {
			return false
		}
	default:
		return false
	}
	lock, ok := project("mise.lock")
	if !ok {
		return false
	}
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(bytes.ReplaceAll(graph, []byte("\r\n"), []byte("\n"))))
	for _, found := range lockedGraph.FindAllSubmatch(lock, -1) {
		if string(found[1]) == folder && string(found[2]) == digest {
			return true
		}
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
