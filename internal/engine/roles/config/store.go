// Package config keeps the role configuration in anti-slop.yaml in a project's
// root, read under the rules of docs/CONFIG.md.
package config

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/domain"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// Store is the port.Store over the folder Dir, the current one when empty.
type Store struct{ Dir string }

var _ port.Store = Store{}

func (s Store) Load(ctx context.Context) (port.Config, bool, port.Failure) {
	if ctx.Err() != nil {
		return port.Config{}, false, port.Cancelled{}
	}
	root, err := os.OpenRoot(cmp.Or(s.Dir, "."))
	if err != nil {
		return port.Config{}, false, port.Failed{Detail: err.Error()}
	}
	defer func() { _ = root.Close() }()
	return load(root)
}

func load(root *os.Root) (port.Config, bool, port.Failure) {
	info, err := root.Lstat(port.File)
	if errors.Is(err, fs.ErrNotExist) {
		return port.Config{}, false, nil
	}
	if err != nil {
		return port.Config{}, false, port.Failed{Detail: err.Error()}
	}
	if !info.Mode().IsRegular() {
		return port.Config{}, false, port.Failed{Detail: port.File + " must be a regular file"}
	}
	data, err := root.ReadFile(port.File)
	if err != nil {
		return port.Config{}, false, port.Failed{Detail: err.Error()}
	}
	c, problems := parse(data)
	if len(problems) > 0 {
		return port.Config{}, false, port.Invalid{Problems: problems}
	}
	return c, true, nil
}

func (s Store) Save(ctx context.Context, c port.Config) port.Failure {
	if ctx.Err() != nil {
		return port.Cancelled{}
	}
	root, err := os.OpenRoot(cmp.Or(s.Dir, "."))
	if err != nil {
		return port.Failed{Detail: err.Error()}
	}
	defer func() { _ = root.Close() }()
	existing, has, failure := load(root)
	if failure != nil {
		return failure
	}
	if has && domain.Equal(existing, c) {
		return nil
	}
	data, err := render(c)
	if err != nil {
		return port.Failed{Detail: err.Error()}
	}
	if err := publish(ctx, root, data, has); err != nil {
		if ctx.Err() != nil {
			return port.Cancelled{}
		}
		return port.Failed{Detail: err.Error()}
	}
	return nil
}

// publish makes the file whole beside its place first, so an interrupt never
// leaves half of it. A new file is linked into place, so a file another run
// made meanwhile is never replaced; an existing one is replaced.
func publish(ctx context.Context, root *os.Root, data []byte, replace bool) error {
	temp := ".anti-slop-" + rand.Text()
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(temp) }()
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if replace {
		return root.Rename(temp, port.File)
	}
	return root.Link(temp, port.File)
}
