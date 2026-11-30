package porttest

import (
	"context"
	"path"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

type Project struct {
	Files  map[string][]byte
	Stacks port.Stacks
}

func (p *Project) Visit(ctx context.Context, visit func(name string) bool) port.Failure {
	for name := range p.Files {
		if ctx.Err() != nil {
			return port.Cancelled{}
		}
		if skipped(name) {
			continue
		}
		if !visit(path.Base(name)) {
			break
		}
	}
	if ctx.Err() != nil {
		return port.Cancelled{}
	}
	return nil
}

func skipped(name string) bool {
	parent := path.Dir(name)
	for part := range strings.SplitSeq(parent, "/") {
		if port.SkipDirectory(part) {
			return true
		}
	}
	return false
}

func (p *Project) Configure(ctx context.Context, stacks port.Stacks) port.Failure {
	if ctx.Err() != nil {
		return port.Cancelled{}
	}
	var targets []string
	if stacks.Go {
		targets = append(targets, ".golangci.yml")
	}
	targets = append(targets, "mise.lock", "mise.toml")
	for _, name := range targets {
		if _, exists := p.Files[name]; exists {
			return port.Failed{Detail: name + " already exists and differs from the generated file"}
		}
	}
	p.Stacks = stacks
	return nil
}
