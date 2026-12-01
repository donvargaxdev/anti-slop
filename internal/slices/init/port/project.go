package port

import (
	"context"
	"strings"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

type Stacks struct {
	Go, TypeScript, Prose bool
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
