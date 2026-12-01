package project

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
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
	return r.Open(name)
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

// staleLayerPolicy is an import policy an earlier init wrote, which the roles
// no longer give any rule for.
const staleLayerPolicy = "# Written by anti-slop init from the roles in anti-slop.yaml. Edit them there.\nversion: 3\n"

// cancelOnceWritten is a context that reports cancellation as soon as the file
// at path exists.
type cancelOnceWritten struct {
	context.Context
	path string
}

func (c cancelOnceWritten) Err() error {
	if _, err := os.Lstat(c.path); err == nil {
		return context.Canceled
	}
	return nil
}

func TestConfigureRemovesStalePolicyUnlessCancelled(t *testing.T) {
	const policyPath = ".anti-slop/go-arch-lint.yml"
	stacks := goStacksWithoutRules(t)
	staleProject := func() string {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".anti-slop"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(policyPath)), []byte(staleLayerPolicy), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	first := staleProject()
	if failure := (Disk{dir: first}).Configure(t.Context(), stacks); failure != nil {
		t.Fatalf("Configure returned %v, want success", failure)
	}
	var written []string
	err := fs.WalkDir(os.DirFS(first), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			written = append(written, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(written)
	if _, err := os.Lstat(filepath.Join(first, filepath.FromSlash(policyPath))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Configure left the policy the roles no longer give: %v", err)
	}
	// Configure writes its files in this order, so the last one is the point
	// after which only the policy is left to settle.
	last := written[len(written)-1]
	second := staleProject()
	ctx := cancelOnceWritten{Context: t.Context(), path: filepath.Join(second, filepath.FromSlash(last))}
	if failure := (Disk{dir: second}).Configure(ctx, stacks); !errors.Is(failure, port.Cancelled{}) {
		t.Errorf("Configure returned %v, want cancellation", failure)
	}
	data, err := os.ReadFile(filepath.Join(second, filepath.FromSlash(policyPath)))
	if err != nil || string(data) != staleLayerPolicy {
		t.Errorf("Configure changed the policy after cancellation: %q, %v", data, err)
	}
}

// goStacksWithoutRules is the stacks of a Go project that has import rules to
// settle but none to write, which is a project whose roles are not declared.
// It sets Layers by name: a field is looked up where a literal would not build
// before the field exists.
func goStacksWithoutRules(t *testing.T) port.Stacks {
	t.Helper()
	stacks := port.Stacks{Go: true}
	layers := reflect.ValueOf(&stacks).Elem().FieldByName("Layers")
	if !layers.IsValid() {
		t.Fatal("port.Stacks has no Layers field for the import rules of a Go project")
	}
	layers.Set(reflect.New(layers.Type().Elem()))
	return stacks
}

// renameFails is a root whose renames fail, as an interrupted replace does.
type renameFails struct{ *os.Root }

func (renameFails) Rename(string, string) error {
	return &fs.PathError{Op: "rename", Path: "policy", Err: fs.ErrPermission}
}

func TestRefreshKeepsPolicyWholeWhenReplacingFails(t *testing.T) {
	const name = port.LayerFile
	stale := port.LayerHeader + "stale\n"
	fresh := port.LayerHeader + "fresh\n"
	for _, tc := range []struct {
		name string
		root func(*os.Root) configurationRoot
	}{
		{"cannot rename", func(r *os.Root) configurationRoot { return renameFails{r} }},
		{"cannot stage", func(r *os.Root) configurationRoot { return stagingRoot{r, false} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := openTestRoot(t)
			if err := root.MkdirAll(path.Dir(name), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := root.WriteFile(name, []byte(stale), 0o600); err != nil {
				t.Fatal(err)
			}
			err := refresh(t.Context(), tc.root(root), name, policy{data: []byte(fresh), wanted: true})
			if err == nil {
				t.Error("refresh reported success for a replace that failed")
			}
			assertFileContents(t, root, name, stale)
			assertPolicyDirectory(t, root)
			if !port.Regenerable(name, []byte(stale)) {
				t.Fatal("the stale policy is not one init may regenerate")
			}
		})
	}
}

func TestRefreshReplacesPolicyWithoutLeavingStagedFiles(t *testing.T) {
	const name = port.LayerFile
	fresh := port.LayerHeader + "fresh\n"
	root := openTestRoot(t)
	if err := root.MkdirAll(path.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(name, []byte(port.LayerHeader+"stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := refresh(t.Context(), root, name, policy{data: []byte(fresh), wanted: true}); err != nil {
		t.Fatalf("refresh returned %v, want success", err)
	}
	assertFileContents(t, root, name, fresh)
	assertPolicyDirectory(t, root)
}

func assertPolicyDirectory(t *testing.T, root *os.Root) {
	t.Helper()
	entries, err := fs.ReadDir(root.FS(), path.Dir(port.LayerFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != path.Base(port.LayerFile) {
		t.Errorf("%s holds %v, want only the policy", path.Dir(port.LayerFile), entries)
	}
}
