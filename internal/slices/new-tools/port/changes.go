package port

import "context"

type Changes interface {
	// Read compares base with HEAD and returns candidate additions and the base
	// Go files in directories with newly added main package source.
	Read(ctx context.Context, base, decisionsDir string) (Snapshot, Failure)
}

type Snapshot struct {
	Added  []File
	BaseGo []File
}

type File struct {
	Path       string
	Executable bool
	Package    string
	Content    []byte
}

//sumtype:decl
type Failure interface {
	changeFailure()
}

type Unavailable struct{}
type Cancelled struct{}

func (*Unavailable) changeFailure() {}
func (*Cancelled) changeFailure()   {}
