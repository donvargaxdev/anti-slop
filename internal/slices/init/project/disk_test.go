package project

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestDiskReportsUnavailableProjectDirectory(t *testing.T) {
	disk := Disk{dir: filepath.Join(t.TempDir(), "absent")}
	visit := disk.Visit(t.Context(), func(string) bool {
		t.Error("unavailable project called the visitor")
		return false
	})
	configure := disk.Configure(t.Context(), port.Stacks{Go: true})
	for operation, failure := range map[string]port.Failure{"visit": visit, "configure": configure} {
		var failed port.Failed
		if !errors.As(failure, &failed) || !strings.Contains(failed.Detail, disk.dir) {
			t.Errorf("%s returned %v, want a failure naming %s", operation, failure, disk.dir)
		}
	}
}

func TestVisitReportsFilesystemError(t *testing.T) {
	tree := os.DirFS(filepath.Join(t.TempDir(), "absent"))
	err := visitFiles(t.Context(), tree, func(string) bool {
		t.Error("failed traversal called the visitor")
		return false
	})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("visit returned %v, want a missing directory error", err)
	}
}

func TestSaveStopsOnCancellation(t *testing.T) {
	for _, stage := range []string{"before preflight", "after preflight"} {
		t.Run(stage, func(t *testing.T) {
			root := openTestRoot(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if stage == "before preflight" {
				cancel()
			}
			tree := &cancellingRoot{Root: root, cancel: cancel}
			err := save(ctx, tree, files{"mise.toml": []byte("fixture")})
			if !errors.Is(err, context.Canceled) {
				t.Errorf("save returned %v, want cancellation", err)
			}
			assertDirectoryEntries(t, root)
		})
	}
}

type cancellingRoot struct {
	*os.Root
	cancel context.CancelFunc
}

func (r *cancellingRoot) Lstat(name string) (fs.FileInfo, error) {
	info, err := r.Root.Lstat(name)
	r.cancel()
	return info, err
}

func TestSaveReportsInaccessiblePaths(t *testing.T) {
	for _, name := range []string{"mise.toml", ".anti-slop/pre-commit"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := root.Close(); err != nil {
				t.Fatal(err)
			}
			err = save(t.Context(), root, files{name: nil})
			if !errors.Is(err, fs.ErrClosed) {
				t.Errorf("save returned %v, want a closed root error", err)
			}
		})
	}
}

type unreadableRoot struct{ *os.Root }

func (unreadableRoot) ReadFile(name string) ([]byte, error) {
	return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrPermission}
}

func TestSaveReportsUnreadableConfiguration(t *testing.T) {
	root := openTestRoot(t)
	data := []byte("owned")
	if err := root.WriteFile("mise.toml", data, 0o600); err != nil {
		t.Fatal(err)
	}
	err := save(t.Context(), unreadableRoot{root}, files{".reviewdog.yml": nil, "mise.toml": data})
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("save returned %v, want a read permission error", err)
	}
	assertFileContents(t, root, "mise.toml", string(data))
	if _, err := root.Lstat(".reviewdog.yml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("save left partial configuration: %v", err)
	}
}

type stagingRoot struct {
	*os.Root
	readOnly bool
}

func (r stagingRoot) OpenFile(name string, flags int, mode fs.FileMode) (*os.File, error) {
	if !r.readOnly {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	file, err := r.Root.OpenFile(name, flags, mode)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	return r.Root.Open(name)
}

func TestSaveReportsStagingFailureAndCleansUp(t *testing.T) {
	for _, tc := range []struct {
		name     string
		readOnly bool
		errorOp  string
	}{
		{"cannot create", false, "open"},
		{"cannot write", true, "write"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := openTestRoot(t)
			err := save(t.Context(), stagingRoot{root, tc.readOnly}, files{"mise.toml": []byte("fixture")})
			var pathError *fs.PathError
			if !errors.As(err, &pathError) || pathError.Op != tc.errorOp {
				t.Errorf("save returned %v, want a staging %s error", err, tc.errorOp)
			}
			assertDirectoryEntries(t, root)
		})
	}
}

func TestPublishReportsBlockedParent(t *testing.T) {
	root := openTestRoot(t)
	if err := root.WriteFile(".anti-slop", []byte("owned"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := publish(root, ".anti-slop/pre-commit", []byte("fixture"))
	var pathError *fs.PathError
	if !errors.As(err, &pathError) || pathError.Path != ".anti-slop" {
		t.Errorf("publish returned %v, want an error creating the parent directory", err)
	}
	assertFileContents(t, root, ".anti-slop", "owned")
}

func TestPublishPreservesFileCreatedBeforeLink(t *testing.T) {
	for _, tc := range []struct {
		name, existing string
		wantConflict   bool
	}{
		{"identical", "generated", false},
		{"different", "user data", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := openTestRoot(t)
			const name = "mise.toml"
			if err := root.WriteFile(name, []byte(tc.existing), 0o600); err != nil {
				t.Fatal(err)
			}
			err := publish(root, name, []byte("generated"))
			if tc.wantConflict {
				if err == nil || !strings.Contains(err.Error(), name+" already exists") {
					t.Errorf("publish returned %v, want a conflict naming %s", err, name)
				}
			} else if err != nil {
				t.Errorf("publish rejected an identical file: %v", err)
			}
			assertFileContents(t, root, name, tc.existing)
			assertDirectoryEntries(t, root, name)
		})
	}
}

func openTestRoot(t *testing.T) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

func assertFileContents(t *testing.T, root *os.Root, name, want string) {
	t.Helper()
	if data, err := root.ReadFile(name); err != nil || string(data) != want {
		t.Errorf("%s contains %q, %v, want %q", name, data, err, want)
	}
}

func assertDirectoryEntries(t *testing.T, root *os.Root, names ...string) {
	t.Helper()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(names) {
		t.Fatalf("project contains %v, want %v", entries, names)
	}
	for i, entry := range entries {
		if entry.Name() != names[i] {
			t.Errorf("project contains %s, want %s", entry.Name(), names[i])
		}
	}
}
