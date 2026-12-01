package porttest

import (
	"bytes"
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	rolestest "github.com/donvargaxdev/anti-slop/internal/engine/roles/port/porttest"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

type Project struct {
	// Roles is the role configuration's store, an empty in-memory one when nil.
	Roles  rolesport.Store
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
	generated := p.Render(stacks)
	targets := slices.Sorted(maps.Keys(generated))
	dirs := directories(p.Files)
	for _, name := range targets {
		if failure := p.checkTarget(name, generated[name], dirs); failure != nil {
			return failure
		}
	}
	for name, data := range generated {
		if existing, exists := p.Files[name]; !exists || port.Regenerable(name, existing) {
			p.Files[name] = bytes.Clone(data)
		}
	}
	for _, owned := range []struct {
		name   string
		wanted bool
	}{{port.LayerFile, stacks.Layers != nil}, {port.FloorFile, stacks.Floors != nil}} {
		existing, exists := p.Files[owned.name]
		replaced := owned.wanted && generated[owned.name] == nil
		if exists && replaced && port.Regenerable(owned.name, existing) {
			delete(p.Files, owned.name)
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
	if dirs[name] || (exists && !bytes.Equal(existing, generated) && !port.Regenerable(name, existing)) {
		return port.Failed{Detail: name + " already exists and differs from the generated file"}
	}
	return nil
}

func (p *Project) GoMod(ctx context.Context) ([]byte, port.Failure) {
	if ctx.Err() != nil {
		return nil, port.Cancelled{}
	}
	return bytes.Clone(p.Files["go.mod"]), nil
}

func (p *Project) Packages(ctx context.Context) ([]string, port.Failure) {
	if ctx.Err() != nil {
		return nil, port.Cancelled{}
	}
	found := map[string]bool{}
	for name := range p.Files {
		if !skipped(name) && strings.HasSuffix(name, ".go") {
			found[path.Dir(name)] = true
		}
	}
	return slices.Sorted(maps.Keys(found)), nil
}

func (p *Project) RoleStore() rolesport.Store {
	if p.Roles == nil {
		p.Roles = &rolestest.Store{}
	}
	return p.Roles
}
