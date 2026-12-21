package porttest

import (
	"bytes"
	"cmp"
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	roles "github.com/donvargaxdev/anti-slop/internal/engine/roles/domain"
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
	// MergeFloors merges init's coverage floors into an existing floors file. The wiring
	// supplies the disk adapter's merge, as it does Render, so the fake imports no adapter.
	// When nil, an existing floors file stays as it is.
	MergeFloors func(existing, generated []byte) ([]byte, bool, error)
	// MergeMise merges init's mise.toml and mise.lock into the project's, which are nil when
	// it has none, and returns the merged files and the folders of the generated sidecars to
	// leave out. The contract suite supplies the disk adapter's merge.
	// When nil, the files are written whole.
	MergeMise func(existingMise, existingLock, generatedMise, generatedLock []byte) (mise, lock []byte, unlocked []string, err error)
	// LockedSidecar says whether a lock sidecar holding existing is a graph an earlier init wrote
	// and the project has not edited, given a reader of the project's files. The contract suite
	// supplies the disk adapter's, so the fake imports no adapter. When nil, none is.
	LockedSidecar func(name string, existing []byte, file func(name string) ([]byte, bool)) bool
}

const (
	miseFile = "mise.toml"
	lockFile = "mise.lock"
)

// floorsFile is the itos-cc.yaml init merges its coverage floors into, with the merge
// the wiring supplies, so the fake keeps what the project set as the adapter does.
const floorsFile = "itos-cc.yaml"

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
	floors, failure := p.planFloors(generated, stacks)
	if failure != nil {
		return failure
	}
	mise, failure := p.planMise(generated)
	if failure != nil {
		return failure
	}
	targets := slices.Sorted(maps.Keys(generated))
	dirs := directories(p.Files)
	for _, name := range targets {
		if failure := p.checkTarget(name, generated[name], dirs); failure != nil {
			return failure
		}
	}
	for name, data := range generated {
		if existing, exists := p.Files[name]; !exists || (p.initWrote(name, existing) && !p.starts(name)) {
			p.Files[name] = bytes.Clone(data)
		}
	}
	if floors != nil {
		p.Files[floorsFile] = floors
	}
	maps.Copy(p.Files, mise)
	existing, exists := p.Files[port.LayerFile]
	if exists && stacks.Layers != nil && generated[port.LayerFile] == nil && port.Regenerable(port.LayerFile, existing) {
		delete(p.Files, port.LayerFile)
	}
	p.Stacks = stacks
	return nil
}

// planFloors takes the floors file out of generated when p merges it, and returns what
// the file holds once init's floors are in, nil when it stays as it is.
func (p *Project) planFloors(generated map[string][]byte, stacks port.Stacks) ([]byte, port.Failure) {
	data := generated[floorsFile]
	delete(generated, floorsFile)
	if !stacks.Coverage {
		return nil, nil
	}
	existing, exists := p.Files[floorsFile]
	if !exists {
		if directories(p.Files)[floorsFile] {
			return nil, port.Failed{Detail: floorsFile + " must be a regular file"}
		}
		return bytes.Clone(data), nil
	}
	if p.MergeFloors == nil {
		return nil, nil
	}
	merged, changed, err := p.MergeFloors(existing, data)
	switch {
	case err != nil:
		return nil, port.Failed{Detail: err.Error()}
	case !changed:
		return nil, nil
	}
	return merged, nil
}

// planMise takes the mise files out of generated, and the sidecars of the tools the project
// pins itself, when p merges them. It returns what the files hold once init's entries are
// in, nothing when p writes them whole.
func (p *Project) planMise(generated map[string][]byte) (map[string][]byte, port.Failure) {
	if p.MergeMise == nil {
		return nil, nil
	}
	mise, lock := generated[miseFile], generated[lockFile]
	delete(generated, miseFile)
	delete(generated, lockFile)
	for _, name := range []string{miseFile, lockFile} {
		if directories(p.Files)[name] {
			return nil, port.Failed{Detail: name + " already exists and is not a regular file"}
		}
	}
	mergedMise, mergedLock, unlocked, err := p.MergeMise(p.Files[miseFile], p.Files[lockFile], mise, lock)
	if err != nil {
		return nil, port.Failed{Detail: err.Error()}
	}
	for name := range generated {
		for _, folder := range unlocked {
			if strings.HasPrefix(name, folder+"/") {
				delete(generated, name)
			}
		}
	}
	return map[string][]byte{miseFile: bytes.Clone(mergedMise), lockFile: bytes.Clone(mergedLock)}, nil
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
	if dirs[name] || (exists && !bytes.Equal(existing, generated) && !p.initWrote(name, existing) && !p.starts(name)) {
		return port.Failed{Detail: name + " already exists and differs from the generated file. A file from a release before headers can be deleted so init writes it again"}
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

// initWrote is whether existing, the contents of the file called name, is one init wrote
// and the project has not taken: it still has init's header, or it is a lock sidecar that
// still has the digest the project's mise.lock pins. The fake does not model the files that
// hold no comment and follow another file's header, as go.sum follows go.mod: it refuses them
// whenever they differ, which the disk adapter does only for a go.mod that has lost its header.
func (p *Project) initWrote(name string, existing []byte) bool {
	if port.Regenerable(name, existing) {
		return true
	}
	return p.LockedSidecar != nil && p.LockedSidecar(name, existing, func(other string) ([]byte, bool) {
		data, found := p.Files[other]
		return data, found
	})
}

// starters are the files init writes only when the project has none and keeps whatever the
// project's holds. The contract suite holds the disk adapter to the same list.
var starters = map[string]bool{"REUSE.toml": true}

// starts is whether the file called name is one init leaves to the project once it exists.
func (*Project) starts(name string) bool {
	return starters[name]
}

func (p *Project) Manifests(ctx context.Context) ([]rolesport.Manifest, port.Failure) {
	if ctx.Err() != nil {
		return nil, port.Cancelled{}
	}
	var manifests []rolesport.Manifest
	for _, name := range slices.Sorted(maps.Keys(p.Files)) {
		if skipped(name) || path.Base(name) != "package.json" {
			continue
		}
		manifest, err := roles.ParseManifest(path.Dir(name), p.Files[name])
		if err != nil {
			return nil, port.Failed{Detail: err.Error()}
		}
		manifests = append(manifests, manifest)
	}
	slices.SortFunc(manifests, func(a, b rolesport.Manifest) int { return cmp.Compare(a.Dir, b.Dir) })
	return manifests, nil
}
