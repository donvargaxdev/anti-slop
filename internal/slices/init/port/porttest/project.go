package porttest

import (
	"bytes"
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

type Project struct {
	Files  map[string][]byte
	Stacks port.Stacks
	Render func(port.Stacks) map[string][]byte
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
	if stacks.TypeScript {
		for _, dir := range []string{
			".mise",
			".mise/locks",
			".mise/locks/npm-oxlint",
			".mise/locks/npm-interfere-landmines",
		} {
			if _, exists := p.Files[dir]; exists {
				return port.Failed{Detail: dir + " must be a project directory"}
			}
		}
	}
	generated := p.Render(stacks)
	targets := slices.Sorted(maps.Keys(generated))
	dirs := directories(p.Files)
	for _, name := range targets {
		if failure := p.checkTarget(name, generated[name], dirs); failure != nil {
			return failure
		}
	}
	for name, data := range generated {
		if _, exists := p.Files[name]; !exists {
			p.Files[name] = bytes.Clone(data)
		}
	}
	p.Stacks = stacks
	return nil
}

func directories(files map[string][]byte) map[string]bool {
	dirs := make(map[string]bool)
	for name := range files {
		for offset, char := range name {
			if char == '/' {
				dirs[name[:offset]] = true
			}
		}
	}
	return dirs
}

func (p *Project) checkTarget(name string, generated []byte, dirs map[string]bool) port.Failure {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if _, exists := p.Files[dir]; exists {
			return port.Failed{Detail: dir + " must be a project directory"}
		}
	}
	existing, exists := p.Files[name]
	if dirs[name] || (exists && !bytes.Equal(existing, generated)) {
		return port.Failed{Detail: name + " already exists and differs from the generated file"}
	}
	return nil
}
