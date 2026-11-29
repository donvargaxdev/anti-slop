package porttest

import (
	"context"
	"maps"
	"path"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

type Project struct {
	Files  map[string][]byte
	Stacks port.Stacks
}

func (p *Project) Visit(ctx context.Context, visit func(name string) bool) port.Failure {
	for name := range maps.Keys(p.Files) {
		if ctx.Err() != nil {
			return port.Cancelled{}
		}
		if !visit(path.Base(name)) {
			break
		}
	}
	return nil
}

func (p *Project) Configure(ctx context.Context, stacks port.Stacks) port.Failure {
	if ctx.Err() != nil {
		return port.Cancelled{}
	}
	p.Stacks = stacks
	return nil
}
