package changescontract

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/gitrepo"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port/porttest"
)

const base = "base"

var (
	scriptFile   = port.File{Path: "tools/bin/new-check", Executable: true, Content: []byte("#!/bin/sh\nexit 0\n")}
	mainFile     = port.File{Path: "tools/new-command/main.go", Package: "main", Content: []byte("package main\n")}
	supportFile  = port.File{Path: "tools/old-command/helper.go", Package: "main", Content: []byte("package main\n")}
	oldMainFile  = port.File{Path: "tools/old-command/main.go", Package: "main", Content: []byte("package main\n")}
	decisionFile = port.File{
		Path:    "records/new.md",
		Content: []byte("## Upstream tools considered\n- ShellCheck\n## Why they do not fit\nShellCheck only checks shell.\n"),
	}
)

func TestChangesContract(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	programs := []port.File{scriptFile, mainFile, supportFile}
	for _, adapter := range []struct {
		name string
		open func(*testing.T) port.Changes
	}{
		{name: "Git", open: gitChanges},
		{name: "fake", open: func(*testing.T) port.Changes {
			return porttest.Changes{Base: base, Snapshot: port.Snapshot{
				Added: append(slices.Clone(programs), decisionFile), BaseGo: []port.File{oldMainFile},
			}}
		}},
	} {
		t.Run(adapter.name, func(t *testing.T) {
			changes := adapter.open(t)
			assertSnapshot(t, changes, "docs/decisions", programs)
			assertSnapshot(t, changes, "records", append(slices.Clone(programs), decisionFile))
			assertFindings(t, changes, "docs/decisions", []string{scriptFile.Path, mainFile.Path})
			assertFindings(t, changes, "records", nil)
			assertReadFailures(t, changes)
		})
	}
}

func assertSnapshot(t *testing.T, changes port.Changes, decisionsDir string, added []port.File) {
	t.Helper()
	got, failure := changes.Read(t.Context(), base, decisionsDir)
	want := port.Snapshot{Added: slices.Clone(added), BaseGo: []port.File{oldMainFile}}
	byPath := func(a, b port.File) int { return strings.Compare(a.Path, b.Path) }
	slices.SortFunc(want.Added, byPath)
	slices.SortFunc(got.Added, byPath)
	if failure != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read with %s = %+v, %T; want %+v with no failure", decisionsDir, got, failure, want)
	}
}

func assertReadFailures(t *testing.T, changes port.Changes) {
	t.Helper()
	got, failure := changes.Read(t.Context(), "missing", "records")
	if _, ok := failure.(*port.Unavailable); !ok || len(got.Added)+len(got.BaseGo) != 0 {
		t.Errorf("Read with missing base = %+v, %T; want empty snapshot and Unavailable", got, failure)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, failure = changes.Read(ctx, base, "records")
	if _, ok := failure.(*port.Cancelled); !ok || len(got.Added)+len(got.BaseGo) != 0 {
		t.Errorf("Read with cancelled context = %+v, %T; want empty snapshot and Cancelled", got, failure)
	}
}

func gitChanges(t *testing.T) port.Changes {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		flags := []string{"-c", "user.name=anti-slop tests", "-c", "user.email=tests@localhost"}
		cmd := exec.CommandContext(t.Context(), "git", append(flags, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(file port.File) {
		t.Helper()
		name := filepath.Join(dir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, file.Content, 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", file.Path)
		if file.Executable {
			git("update-index", "--chmod=+x", "--", file.Path)
		}
	}
	git("init", "--quiet")
	oldScript := port.File{Path: "tools/bin/old-check", Executable: true, Content: scriptFile.Content}
	write(oldScript)
	write(oldMainFile)
	git("commit", "--quiet", "-m", "base")
	git("tag", base)
	for _, file := range []port.File{scriptFile, mainFile, supportFile, decisionFile} {
		write(file)
	}
	oldScript.Content = []byte("#!/bin/sh\nexit 1\n")
	write(oldScript)
	git("commit", "--quiet", "-m", "add and edit tools")
	return gitrepo.Repository{Dir: dir}
}
