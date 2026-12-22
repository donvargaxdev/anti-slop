package project

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	roles "github.com/donvargaxdev/anti-slop/internal/engine/roles/domain"
	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

type Disk struct {
	// Roles keeps the role configuration in the project's root.
	Roles rolesport.Store
	// Self is the version of anti-slop to pin in the project, "" for a binary that
	// knows no version.
	Self string
	// Notes receives a line for each value init left as the project had it, nil
	// to say nothing.
	Notes io.Writer
	dir   string
}

func (d Disk) RoleStore() rolesport.Store { return d.Roles }

func (d Disk) openRoot() (*os.Root, error) {
	return os.OpenRoot(cmp.Or(d.dir, "."))
}

func (d Disk) Visit(ctx context.Context, visit func(name string) bool) port.Failure {
	root, err := d.openRoot()
	if err != nil {
		return classify(ctx, err)
	}
	defer func() { _ = root.Close() }()
	return classify(ctx, visitFiles(ctx, root.FS(), visit))
}

func visitFiles(ctx context.Context, tree fs.FS, visit func(string) bool) error {
	return fs.WalkDir(tree, ".", func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() && port.SkipDirectory(entry.Name()) {
			return fs.SkipDir
		}
		if entry.Type().IsRegular() && !visit(entry.Name()) {
			return fs.SkipAll
		}
		return nil
	})
}

func (d Disk) Configure(ctx context.Context, stacks port.Stacks) port.Failure {
	if err := ctx.Err(); err != nil {
		return classify(ctx, err)
	}
	root, err := d.openRoot()
	if err != nil {
		return classify(ctx, err)
	}
	defer func() { _ = root.Close() }()
	stacks.Self = d.Self
	stacks.Hooks = hooksOf(stacks)
	nodePinned, err := pinsNode(root)
	if err != nil {
		return classify(ctx, err)
	}
	generated := configuration(stacks, nodePinned)
	layers := policy{data: take(generated, port.LayerFile), wanted: stacks.Layers != nil}
	vale := policy{data: take(generated, port.ValeFile)}
	if _, err := plan(root, port.ValeFile, vale); err != nil {
		return classify(ctx, err)
	}
	if _, err := plan(root, port.LayerFile, layers); err != nil {
		return classify(ctx, err)
	}
	hooks, err := planHooks(root, generated, stacks)
	if err != nil {
		return classify(ctx, err)
	}
	lint, err := planYAML(root, generated, ".golangci.yml", golangciMerge())
	if err != nil {
		return classify(ctx, err)
	}
	custom, err := planYAML(root, generated, ".custom-gcl.yml", customGCLMerge())
	if err != nil {
		return classify(ctx, err)
	}
	floors, err := planFloors(root, generated, stacks.Coverage)
	if err != nil {
		return classify(ctx, err)
	}
	mise, lock, err := planMise(root, generated)
	if err != nil {
		return classify(ctx, err)
	}
	if err := useCustomBinary(generated, custom); err != nil {
		return classify(ctx, err)
	}
	if err := save(ctx, root, generated); err != nil {
		return classify(ctx, err)
	}
	if err := applyAll(root, lock, mise); err != nil {
		return classify(ctx, err)
	}
	if err := refresh(ctx, root, port.ValeFile, vale); err != nil {
		return classify(ctx, err)
	}
	if err := refresh(ctx, root, port.LayerFile, layers); err != nil {
		return classify(ctx, err)
	}
	if err := applyAll(root, hooks, lint, custom, floors); err != nil {
		return classify(ctx, err)
	}
	d.say(lint.notes, custom.notes, mise.notes)
	if stacks.Hooks == nil {
		return nil
	}
	return classify(ctx, includeHooks(ctx, cmp.Or(d.dir, ".")))
}

// useCustomBinary points the generated runner at the binary the project's own
// .custom-gcl.yml has golangci-lint build, when it names another place.
func useCustomBinary(generated files, custom fileMerge) error {
	runner, ok := generated[".reviewdog.yml"]
	if !ok || custom.data == nil {
		return nil
	}
	binary, err := customBinary(custom.data)
	if err != nil {
		return err
	}
	generated[".reviewdog.yml"] = bytes.ReplaceAll(runner, []byte(goRunner), []byte(goRunnerFor(binary)))
	return nil
}

// say tells the user what init left as the project had it, one line each.
func (d Disk) say(notes ...[]string) {
	if d.Notes == nil {
		return
	}
	for _, group := range notes {
		for _, note := range group {
			_, _ = fmt.Fprintf(d.Notes, "anti-slop: %s\n", note)
		}
	}
}

// fileMerge is what init has to do to a configuration file it merges into: the
// Git hooks file and the golangci-lint files. notes say what it left as the
// project had it.
type fileMerge struct {
	name   string
	action change
	data   []byte
	notes  []string
}

func applyAll(root configurationRoot, merges ...fileMerge) error {
	for _, merge := range merges {
		if err := merge.apply(root); err != nil {
			return err
		}
	}
	return nil
}

func (m fileMerge) apply(root configurationRoot) error {
	switch m.action {
	case create:
		return publish(root, m.name, m.data)
	case replace:
		return overwrite(root, m.name, m.data)
	}
	return nil
}

// take removes the file called name from generated and returns its contents,
// nil when generated has none.
func take(generated files, name string) []byte {
	data := generated[name]
	delete(generated, name)
	return data
}

func classify(ctx context.Context, err error) port.Failure {
	if ctx.Err() != nil {
		return port.Cancelled{}
	}
	if err == nil {
		return nil
	}
	return port.Failed{Detail: err.Error()}
}

type configurationRoot interface {
	Lstat(string) (fs.FileInfo, error)
	ReadFile(string) ([]byte, error)
	MkdirAll(string, fs.FileMode) error
	OpenFile(string, int, fs.FileMode) (*os.File, error)
	Remove(string) error
	Link(string, string) error
	Rename(string, string) error
}

func save(ctx context.Context, root configurationRoot, generated files) error {
	targets := slices.Sorted(maps.Keys(generated))
	actions := make(map[string]change)
	for _, name := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := checkParents(root, name); err != nil {
			return err
		}
		action, err := planWhole(root, name, generated[name])
		if err != nil {
			return err
		}
		actions[name] = action
	}
	for _, name := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch actions[name] {
		case create:
			if err := publish(root, name, generated[name]); err != nil {
				return err
			}
		case replace:
			if err := overwrite(root, name, generated[name]); err != nil {
				return err
			}
		}
	}
	return nil
}

// refusal is the sentence a refusal of a file init writes whole ends with. A file from a
// release before init wrote headers has none, so the project cannot tell it from an edit.
const refusal = "A file from a release before headers can be deleted so init writes it again"

// planWhole is what writing the file called name, which init writes whole as data, has to
// do: create it, replace the one init wrote earlier, or keep an identical one. A file that
// differs and is not init's is refused.
func planWhole(root configurationRoot, name string, data []byte) (change, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return create, nil
	}
	if err != nil {
		return keep, err
	}
	if info.Mode().IsRegular() {
		existing, err := root.ReadFile(name)
		if err != nil {
			return keep, err
		}
		switch {
		case bytes.Equal(existing, data), starters[name]:
			return keep, nil
		case initWrote(root, name, existing) || lockedSidecar(root, name, existing):
			return replace, nil
		}
	}
	return keep, fmt.Errorf("%s already exists and differs from the generated file. %s", name, refusal)
}

// initWrote is whether existing, the contents of the file called name, is one init wrote
// and the project has not taken: it still begins with init's header, or it can hold no
// header and follows the header of the file init writes with it.
func initWrote(root configurationRoot, name string, existing []byte) bool {
	if port.Regenerable(name, existing) || replacesOxlint(name, existing) {
		return true
	}
	leader, follows := companions[name]
	if !follows {
		return false
	}
	info, err := root.Lstat(leader)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	head, err := root.ReadFile(leader)
	return err == nil && port.Regenerable(leader, head)
}

func checkParents(root configurationRoot, name string) error {
	dir := path.Dir(name)
	if dir == "." {
		return nil
	}
	var parent string
	for _, part := range strings.Split(dir, "/") {
		parent = path.Join(parent, part)
		info, err := root.Lstat(parent)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s must be a project directory", parent)
		}
	}
	return nil
}

func identical(root configurationRoot, name string, data []byte) (bool, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode().IsRegular() && info.Size() == int64(len(data)) {
		existing, err := root.ReadFile(name)
		if err != nil {
			return false, err
		}
		if bytes.Equal(existing, data) {
			return true, nil
		}
	}
	return false, fmt.Errorf("%s already exists and differs from the generated file", name)
}

// stage writes data to a new file beside name and returns its path. The file
// is the caller's to move or remove.
func stage(root configurationRoot, name string, data []byte) (string, error) {
	dir := path.Dir(name)
	if err := root.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	temp := path.Join(dir, ".anti-slop-"+rand.Text())
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return "", errors.Join(err, root.Remove(temp))
	}
	return temp, nil
}

// change is what writing a generated file has to do.
type change int

const (
	keep change = iota
	create
	replace
	remove
)

// policy is what init holds for the file it owns: the generated contents, nil
// when the roles give none, and whether the project has import rules at all.
type policy struct {
	data   []byte
	wanted bool
}

// plan is what writing the policy file called name has to do. A file init
// wrote earlier is replaced as a whole, or removed once the roles give no
// rules. One it did not write is refused when there are rules to write, as
// is any other that differs, and is left alone when there are none.
func plan(root configurationRoot, name string, p policy) (change, error) {
	if p.data == nil && !p.wanted {
		return keep, nil
	}
	if err := checkParents(root, name); err != nil {
		return keep, err
	}
	existing, err := root.ReadFile(name)
	ours := port.Regenerable(name, existing)
	switch {
	case errors.Is(err, fs.ErrNotExist) && p.data != nil:
		return create, nil
	case errors.Is(err, fs.ErrNotExist):
		return keep, nil
	case err != nil:
		return keep, err
	case p.data == nil && ours:
		return remove, nil
	case p.data == nil, bytes.Equal(existing, p.data):
		return keep, nil
	case !ours:
		return keep, fmt.Errorf("%s already exists and differs from the generated file. %s", name, refusal)
	}
	return replace, nil
}

func refresh(ctx context.Context, root configurationRoot, name string, p policy) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	action, err := plan(root, name, p)
	switch {
	case err != nil || action == keep:
		return err
	case action == remove:
		return root.Remove(name)
	case action == create:
		return publish(root, name, p.data)
	}
	return overwrite(root, name, p.data)
}

// overwrite replaces name with data by renaming a staged file over it, so an
// interrupted write leaves the old file whole rather than a truncated one.
func overwrite(root configurationRoot, name string, data []byte) error {
	temp, err := stage(root, name, data)
	if err != nil {
		return err
	}
	if err := root.Rename(temp, name); err != nil {
		return errors.Join(err, root.Remove(temp))
	}
	return nil
}

func publish(root configurationRoot, name string, data []byte) error {
	temp, err := stage(root, name, data)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(temp) }()
	if err := root.Link(temp, name); errors.Is(err, fs.ErrExist) {
		_, err := identical(root, name, data)
		return err
	} else {
		return err
	}
}

func (d Disk) GoMod(ctx context.Context) ([]byte, port.Failure) {
	root, err := d.openRoot()
	if err != nil {
		return nil, classify(ctx, err)
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat("go.mod")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, classify(ctx, nil)
	}
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("go.mod must be a regular file")
	}
	if err != nil {
		return nil, classify(ctx, err)
	}
	data, err := root.ReadFile("go.mod")
	return data, classify(ctx, err)
}

func (d Disk) Packages(ctx context.Context) ([]string, port.Failure) {
	root, err := d.openRoot()
	if err != nil {
		return nil, classify(ctx, err)
	}
	defer func() { _ = root.Close() }()
	dirs, err := packageDirectories(ctx, root.FS())
	return dirs, classify(ctx, err)
}

func packageDirectories(ctx context.Context, tree fs.FS) ([]string, error) {
	found := map[string]bool{}
	err := fs.WalkDir(tree, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() && port.SkipDirectory(entry.Name()) {
			return fs.SkipDir
		}
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".go") {
			found[path.Dir(name)] = true
		}
		return nil
	})
	return slices.Sorted(maps.Keys(found)), err
}

// lockedSidecar is whether existing, the contents of the file called name, is a lock sidecar
// an earlier init wrote that the project has not edited, by the digest its mise.lock holds.
// A sidecar of an older release has no header and may differ from the one the release writes
// now, such as a graph resolved before a newer publish.
func lockedSidecar(root configurationRoot, name string, existing []byte) bool {
	return LockedSidecar(name, existing, func(other string) ([]byte, bool) {
		data, found, err := readExisting(root, other)
		return data, found && err == nil
	})
}

// maxManifest bounds a package.json that is read: a manifest is a few kilobytes.
const maxManifest = 1 << 20

func (d Disk) Manifests(ctx context.Context) ([]rolesport.Manifest, port.Failure) {
	root, err := d.openRoot()
	if err != nil {
		return nil, classify(ctx, err)
	}
	defer func() { _ = root.Close() }()
	var manifests []rolesport.Manifest
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() && port.SkipDirectory(entry.Name()) {
			return fs.SkipDir
		}
		if !entry.Type().IsRegular() || entry.Name() != "package.json" {
			return nil
		}
		data, err := readLimited(root, name, maxManifest)
		if err != nil {
			return err
		}
		manifest, err := roles.ParseManifest(path.Dir(name), data)
		if err == nil {
			manifests = append(manifests, manifest)
		}
		return err
	})
	slices.SortFunc(manifests, func(a, b rolesport.Manifest) int { return cmp.Compare(a.Dir, b.Dir) })
	return manifests, classify(ctx, err)
}

// readLimited is the file called name, which must be no larger than limit bytes.
func readLimited(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = fmt.Errorf("%s is larger than %d bytes", name, limit)
	}
	return data, err
}
