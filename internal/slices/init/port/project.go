package port

import "context"

type Stacks struct {
	Go, TypeScript, Prose bool
}

type Project interface {
	Visit(ctx context.Context, visit func(name string) bool) Failure
	Configure(ctx context.Context, stacks Stacks) Failure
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

type Failed struct{ Detail string }

func (f Failed) Error() string { return f.Detail }
func (Failed) projectFailure() {}

type Cancelled struct{}

func (Cancelled) Error() string   { return "interrupted" }
func (Cancelled) projectFailure() {}
