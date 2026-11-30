package project

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

type Disk struct {
	dir string
}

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
	generated, err := configuration(ctx, stacks)
	if err != nil {
		return classify(ctx, err)
	}
	return classify(ctx, save(ctx, root, generated))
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
}

func save(ctx context.Context, root configurationRoot, generated files) error {
	targets := slices.Sorted(maps.Keys(generated))
	var missing []string
	for _, name := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := checkParents(root, name); err != nil {
			return err
		}
		present, err := identical(root, name, generated[name])
		if err != nil {
			return err
		}
		if !present {
			missing = append(missing, name)
		}
	}
	for _, name := range missing {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := publish(root, name, generated[name]); err != nil {
			return err
		}
	}
	return nil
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

func publish(root configurationRoot, name string, data []byte) error {
	dir := path.Dir(name)
	if err := root.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	temp := path.Join(dir, ".anti-slop-"+rand.Text())
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(temp) }()
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	if err := root.Link(temp, name); errors.Is(err, fs.ErrExist) {
		_, err := identical(root, name, data)
		return err
	} else {
		return err
	}
}
