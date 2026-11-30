package project

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestLockReportsWorkspaceOpenFailure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	generated := files{}
	lock, err := lockInWorkspace(t.Context(), dir, generated)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("lock returned %v, want a missing workspace error", err)
	}
	if lock != "" || len(generated) != 0 {
		t.Errorf("unavailable workspace generated configuration: lock %q, files %v", lock, generated)
	}
}

func TestLockReportsManifestWriteFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "mise.toml"), 0o700); err != nil {
		t.Fatal(err)
	}
	generated := files{}
	lock, err := lockInWorkspace(t.Context(), dir, generated)
	var pathError *fs.PathError
	if !errors.As(err, &pathError) || filepath.Base(pathError.Path) != "mise.toml" {
		t.Errorf("lock returned %v, want a failure writing mise.toml", err)
	}
	if lock != "" || len(generated) != 0 {
		t.Errorf("blocked manifest generated configuration: lock %q, files %v", lock, generated)
	}
}
