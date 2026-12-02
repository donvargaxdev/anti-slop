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
	// Hooks is set by init for every project, whatever it holds. Its commands
	// are the ones the detected languages add; nil writes no hooks file.
	Hooks *Hooks
	// Notices is the module path of a project with a go.mod, which gets the
	// notices task, and "" for any other.
	Notices string
	// Self is the version of anti-slop that init pins for the new-tools report, which
	// every project gets, and "" when the running binary knows no version to pin.
	Self string
}

// Hooks are the commands init registers for the Git events it owns. Each
// detected language adds its own; a project that adds none still gets both
// events, and the hooks then do nothing.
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

// GoFormatCommand runs gofmt on the staged Go files, rewriting each and staging
// it again. A file that also has changes not staged is never staged whole: it is
// refused while its staged version is not formatted or gofmt cannot read it. xargs gets no -r, which
// BSD's lacks; the loop does nothing when it is handed no path.
const GoFormatCommand = `git diff --cached --name-only -z --diff-filter=ACMR -- '*.go' | xargs -0 sh -c ` +
	`'for f; do if git diff --quiet -- "$f"; then gofmt -w -- "$f" && git add -- "$f" || exit 1; ` +
	`else out=$(git cat-file blob ":0:$f" | gofmt -l 2>&1) || { echo "$f has unstaged changes and gofmt failed on its staged version: $out" >&2; exit 1; }; ` +
	`test -z "$out" || { echo "$f is not gofmt-formatted and has unstaged changes" >&2; exit 1; }; fi; done' sh`

// SecretsScanCommand is what the secrets task runs: gitleaks over every commit, with each
// finding redacted and named by its rule. Tasks run in mise's environment, which has the
// pinned gitleaks on the PATH.
const SecretsScanCommand = "gitleaks git --redact --verbose --no-banner --no-color" //nolint:gosec // G101: a gitleaks command line, not a credential

// SecretsHookCommand scans the staged changes before a commit is made, redacted like the
// task. A hook runs outside mise's environment, so mise puts the pinned gitleaks on the PATH.
const SecretsHookCommand = "mise exec -- gitleaks git --staged --redact --verbose --no-banner --no-color" //nolint:gosec // G101: a gitleaks command line, not a credential

// GoVetCommand vets every package of the module before a push.
const GoVetCommand = "go vet ./..."

// LayerFile is the import policy init writes from the declared roles. It is
// wholly init's: a later init replaces it when the roles change, and removes it
// when they no longer give any rule, but only while it begins with LayerHeader,
// so a file someone else wrote is refused when there are rules to write, and
// left alone when there are none.
const LayerFile = ".anti-slop/go-arch-lint.yml"

// LayerHeader is the first line of a LayerFile that init wrote.
const LayerHeader = "# Written by anti-slop init from the roles in anti-slop.yaml. Edit them there.\n"

// Regenerable is whether init may replace the existing file called name,
// holding existing, with a newer generated one.
func Regenerable(name string, existing []byte) bool {
	return name == LayerFile && strings.HasPrefix(string(existing), LayerHeader)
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
