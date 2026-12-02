package domain

import (
	"context"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
)

// unreadableGoMod is a project whose go.mod cannot be read.
type unreadableGoMod struct{ porttest.Project }

func (*unreadableGoMod) GoMod(context.Context) ([]byte, port.Failure) {
	return nil, port.Failed{Detail: "go.mod must be a regular file"}
}

func TestInitializeStopsWhenGoModCannotBeRead(t *testing.T) {
	p := &unreadableGoMod{porttest.Project{Files: map[string][]byte{"a.go": nil}, Render: renderGoOnly}}
	failure := Initialize(t.Context(), p)
	if failed, ok := failure.(port.Failed); !ok || failed.Detail != "go.mod must be a regular file" {
		t.Errorf("Initialize returned %v, want the failure of go.mod", failure)
	}
	if p.Stacks != (port.Stacks{}) {
		t.Errorf("Initialize configured %+v after the failure", p.Stacks)
	}
}
