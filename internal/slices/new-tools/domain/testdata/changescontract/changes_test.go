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
	brokenGo     = port.File{Path: "tools/library/broken.go", Content: []byte("not Go source\n")}
	supportFile  = port.File{Path: "tools/old-command/helper.go", Package: "main", Content: []byte("package main\n")}
	oldMainFile  = port.File{Path: "tools/old-command/main.go", Package: "main", Content: []byte("package main\n")}
	oldLibrary   = port.File{Path: "tools/library/main.go", Package: "library", Content: []byte("package library\n")}
	oldScript    = port.File{Path: "tools/bin/old-check", Executable: true, Content: []byte("#!/bin/sh\nexit 0\n")}
	executable   = port.File{Path: "tools/bin/data", Executable: true, Content: []byte("Plain data.\n")}
	decisionFile = port.File{
		Path:    "records/new.md",
		Content: []byte("## Upstream tools considered\n- ShellCheck\n## Why they do not fit\nShellCheck only checks shell.\n"),
	}
)

func TestChangesContract(t *testing.T) {
	candidates := []port.File{scriptFile, mainFile, supportFile, executable, brokenGo}
	before := []port.File{oldScript, oldMainFile, oldLibrary}
	editedScript := oldScript
	editedScript.Content = []byte("#!/bin/sh\nexit 1\n")
	head := append(slices.Clone(candidates), decisionFile, editedScript, oldMainFile, oldLibrary,
		port.File{Path: "README.md", Content: []byte("Unrelated addition.\n")},
		port.File{Path: "tools/bin/sample", Content: scriptFile.Content},
		port.File{Path: "tools/new-command/example_test.go", Content: mainFile.Content},
		port.File{Path: "tools/new-command/_ignored.go", Content: mainFile.Content},
		port.File{Path: "tools/new-command/.hidden.go", Content: mainFile.Content},
		port.File{Path: "records/example.txt", Content: decisionFile.Content},
	)
	for _, adapter := range []struct {
		name string
		open func(*testing.T, []port.File, []port.File) port.Changes
	}{
		{name: "Git", open: gitChanges},
		{name: "fake", open: func(_ *testing.T, before, head []port.File) port.Changes {
			return porttest.Changes{Base: base, Before: before, Head: head}
		}},
	} {
		t.Run(adapter.name, func(t *testing.T) {
			changes := adapter.open(t, before, head)
			assertSnapshot(t, changes, "docs/decisions", candidates)
			assertSnapshot(t, changes, "records", append(slices.Clone(candidates), decisionFile))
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

func gitChanges(t *testing.T, before, head []port.File) port.Changes {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		flags := []string{"-c", "user.name=anti-slop tests", "-c", "user.email=tests@localhost"}
		cmd := exec.CommandContext(t.Context(), "git", append(flags, args...)...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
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
	for _, file := range before {
		write(file)
	}
	git("commit", "--quiet", "-m", "base")
	git("tag", base)
	for _, file := range head {
		write(file)
	}
	git("commit", "--quiet", "-m", "add and edit tools")
	return gitrepo.Repository{Dir: dir}
}
