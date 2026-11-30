package changescontract

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/gitrepo"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
)

const gitFailure = "ANTI_SLOP_FIXTURE_GIT_FAILURE"

func TestGitReadFailures(t *testing.T) {
	// Reuse this test executable as a Git subprocess that can fail each
	// object read independently, even on hosts without a shell.
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "git"
	if strings.HasSuffix(executable, ".exe") {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	repo := gitrepo.Repository{Dir: t.TempDir()}
	t.Setenv(gitFailure, "none")
	snapshot, failure := repo.Read(t.Context(), base, "docs/decisions")
	if failure != nil || len(snapshot.Added) != 1 || len(snapshot.BaseGo) != 1 {
		t.Fatalf("expected the Git fixture to return both files, got %+v, %T", snapshot, failure)
	}
	for _, step := range []string{"base tree", "head tree", "malformed tree", "new blob", "base blob"} {
		t.Run(step, func(t *testing.T) {
			t.Setenv(gitFailure, step)
			snapshot, failure := repo.Read(t.Context(), base, "docs/decisions")
			if _, ok := failure.(*port.Unavailable); !ok || len(snapshot.Added)+len(snapshot.BaseGo) != 0 {
				t.Errorf("Read with failed %s = %+v, %T; want empty snapshot and Unavailable", step, snapshot, failure)
			}
		})
	}
}

func TestMain(m *testing.M) {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if name == "git" {
		os.Exit(runGitFixture(os.Args[1:], os.Getenv(gitFailure)))
	}
	os.Exit(m.Run())
}

func runGitFixture(args []string, fail string) int {
	const oldEntry = "100644 blob old\ttools/check/old.go\x00"
	const newEntry = "100644 blob new\ttools/check/new.go\x00"
	var step, out string
	switch {
	case len(args) == 7 && args[3] == "rev-parse":
		out = "base-commit\n"
	case len(args) == 10 && args[3] == "ls-tree":
		step, out = "base tree", oldEntry
		if args[6] == "HEAD" {
			step, out = "head tree", oldEntry+newEntry
		}
		if fail == "malformed tree" {
			out = "unexpected entry\x00"
		}
	case len(args) == 6 && args[3] == "cat-file":
		step, out = "base blob", "package main\n"
		if args[5] == "new" {
			step = "new blob"
		}
	default:
		fmt.Fprintln(os.Stderr, "unexpected Git arguments:", args)
		return 2
	}
	if step == fail {
		return 1
	}
	fmt.Fprint(os.Stdout, out)
	return 0
}
