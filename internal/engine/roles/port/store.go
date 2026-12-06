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

// Slice is a named slice and the globs of the package directories it owns.
type Slice struct {
	Name  string
	Paths []string
}

// Go is what the configuration says about the project's Go code.
type Go struct {
	Module string
	Roles  []Role
	Slices []Slice
}

// Config is the whole configuration. The domain package judges it.
type Config struct {
	Version int
	Go      Go
	// DocCaps maps the path of a document to the most characters it may hold. Nil
	// when the file has no doc_caps key, which init fills with its defaults; empty
	// when the project capped nothing.
	DocCaps map[string]int
}

// Component is a group of package directories that share an owner: the packages
// of one slice, or the unowned packages of one role. A check that judges
// imports reads the components, never the globs they came from.
type Component struct {
	// Name is "slice-<name>" for the packages a slice owns and "role-<name>"
	// for the unowned packages of a role.
	Name string
	// Dirs are the package directories, from the project's root, sorted.
	Dirs []string
	// MayImport names the components these packages may import, itself
	// included. Every project package of another component is forbidden,
	// except where Any is set.
	MayImport []string
	// Any is whether the packages may import every package of the project.
	Any bool
}

// Layers is the owner-scoped import policy of a project's declared roles, and the
// globs those roles and slices were declared with, for a check that holds a rule for
// each declared package rather than for the packages that exist today.
type Layers struct {
	Components []Component
	// Globs are every glob of the declared roles, then of the slices, in the order
	// declared and without repeats. Empty until a role or a slice is declared.
	Globs []string
}
