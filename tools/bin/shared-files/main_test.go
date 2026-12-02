package main_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	port   = "internal/slices/init/port/project.go"
	domain = "internal/slices/init/domain/init.go"
	gone   = "\x00delete"
)

var (
	buildOnce sync.Once
	built     string
	buildErr  error
)

// program builds the command once and returns its path: the tests run the program as a user
// does, over real Git repositories.
func program(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "shared-files")
		if err != nil {
			buildErr = err
			return
		}
		built = filepath.Join(dir, "shared-files")
		if out, err := exec.Command("go", "build", "-o", built, ".").CombinedOutput(); err != nil {
			buildErr = &buildFailure{err, string(out)}
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return built
}

type buildFailure struct {
	err error
	out string
}

func (b *buildFailure) Error() string { return "go build: " + b.err.Error() + "\n" + b.out }

// repo makes a Git repository with a commit for each step: the files it writes, or removes
// when the content is gone. It returns the directory.
func repo(t *testing.T, steps ...map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	for _, files := range steps {
		for name, content := range files {
			file := filepath.Join(dir, filepath.FromSlash(name))
			if content == gone {
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "--all")
		git("commit", "-q", "--allow-empty", "-m", "step")
	}
	return dir
}

// run runs the program in dir with the environment and arguments, and returns its exit code
// and what it wrote.
func run(t *testing.T, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(program(t), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, stdout.String(), stderr.String()
}

// lines are what the program prints for a change from the first commit to the second.
func lines(t *testing.T, first, second map[string]string) []string {
	t.Helper()
	code, out, errText := run(t, repo(t, first, second), nil, "-base", "HEAD~1")
	if code != 0 || errText != "" {
		t.Fatalf("exit %d, stderr %q, want 0 and nothing", code, errText)
	}
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

func TestReportNamesEachSharedFileAChangeThatAddsACheckEdits(t *testing.T) {
	got := lines(t,
		map[string]string{"MAP.md": "a", "docs/init.md": "a", domain: "a", port: "a"},
		map[string]string{"MAP.md": "b", domain: "b", "docs/init-checks/x.md": "n"})
	want := []string{domain, "MAP.md"}
	if len(got) != len(want) {
		t.Fatalf("report = %q, want one line for each of %q", got, want)
	}
	for i, line := range got {
		prefix := want[i] + ": shared-files: this change adds docs/init-checks/x.md and also edits " + want[i] + ","
		if !strings.HasPrefix(line, prefix) {
			t.Errorf("line %d = %q, want it to begin %q", i, line, prefix)
		}
	}
}

func TestReportCountsAddedRemovedAndChangedSharedFilesAsEdits(t *testing.T) {
	for name, tc := range map[string]struct{ before, after string }{
		"added":   {"", "x"},
		"removed": {"x", gone},
		"changed": {"x", "y"},
	} {
		first := map[string]string{"README.md": "r"}
		if tc.before != "" {
			first["MAP.md"] = tc.before
		}
		got := lines(t, first, map[string]string{"MAP.md": tc.after, "docs/init-checks/x.md": "n"})
		if len(got) != 1 || !strings.HasPrefix(got[0], "MAP.md: shared-files:") {
			t.Errorf("%s: report = %q, want one line for MAP.md", name, got)
		}
	}
}

func TestReportSaysNothingWithoutAnAddedCheck(t *testing.T) {
	first := map[string]string{"MAP.md": "a", "docs/init-checks/x.md": "n", "internal/slices/init/project/x.go": "n"}
	register := "func init() { register(check{name: \"y\"}) }"
	for name, second := range map[string]map[string]string{
		"an edited check":         {"docs/init-checks/x.md": "m", "internal/slices/init/project/x.go": "m"},
		"the README":              {"docs/init-checks/README.md": "r"},
		"a file of another kind":  {"docs/init-checks/x.txt": "r", "docs/init-checks/sub/y.md": "r"},
		"a test of the adapter":   {"internal/slices/init/project/y_test.go": register},
		"a Go file with no check": {"internal/slices/init/project/helper.go": "package project"},
		"another folder":          {"internal/slices/init/project/templates/z.go": register},
	} {
		second["MAP.md"] = "b"
		if got := lines(t, first, second); len(got) != 1 || got[0] != "" {
			t.Errorf("%s: report = %q, want nothing", name, got)
		}
	}
}

func TestReportTakesAGoFileThatRegistersACheckAsAddingOne(t *testing.T) {
	got := lines(t, map[string]string{"MAP.md": "a"}, map[string]string{
		"MAP.md":                                 "b",
		"internal/slices/init/project/y.go":      "func init() { register(check{name: \"y\"}) }",
		"internal/slices/init/project/helper.go": "package project",
	})
	if len(got) != 1 || !strings.Contains(got[0], "adds internal/slices/init/project/y.go and also") || strings.Contains(got[0], "helper.go") {
		t.Errorf("report = %q, want one line naming only y.go", got)
	}
}

func TestReportQuotesAPathWithAControlCharacter(t *testing.T) {
	got := lines(t, map[string]string{"MAP.md": "a"}, map[string]string{"MAP.md": "b", "docs/init-checks/a\nb.md": "n"})
	if len(got) != 1 || !strings.Contains(got[0], `"docs/init-checks/a\nb.md"`) {
		t.Errorf("report = %q, want the path quoted on one line", got)
	}
}

func TestRunComparesCommittedTreesAndWarnsOnly(t *testing.T) {
	dir := repo(t,
		map[string]string{"MAP.md": "one\n", "docs/init-checks/README.md": "r\n"},
		map[string]string{"MAP.md": "two\n", "docs/init-checks/new.md": "n\n"},
	)
	// An uncommitted edit is not part of the change.
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "init.md"), []byte("dirty"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errText := run(t, dir, nil, "-base", "HEAD~1")
	if code != 0 || errText != "" {
		t.Fatalf("exit %d, stderr %q, want 0 and nothing", code, errText)
	}
	if want := "MAP.md: shared-files: this change adds docs/init-checks/new.md and also edits MAP.md,"; !strings.HasPrefix(out, want) || strings.Count(out, "\n") != 1 {
		t.Errorf("stdout = %q, want one line beginning %q", out, want)
	}
	code, out, _ = run(t, dir, []string{"ANTI_SLOP_MERGE_BASE=HEAD~1"})
	if code != 0 || !strings.HasPrefix(out, "MAP.md: shared-files:") {
		t.Errorf("with the merge base in the environment: exit %d, stdout %q", code, out)
	}
	if code, out, _ := run(t, dir, nil, "-base", "HEAD"); code != 0 || out != "" {
		t.Errorf("a change of nothing: exit %d, stdout %q, want 0 and nothing", code, out)
	}
}

func TestRunRefusesWhatItCannotRead(t *testing.T) {
	dir := repo(t, map[string]string{"MAP.md": "one\n"})
	for name, tc := range map[string]struct {
		dir  string
		args []string
	}{
		"no base":                           {dir, nil},
		"a newline":                         {dir, []string{"-base", "HEAD\nx"}},
		"an argument":                       {dir, []string{"-base", "HEAD", "extra"}},
		"an unknown flag":                   {dir, []string{"-nope"}},
		"an unknown base":                   {dir, []string{"-base", "no-such-revision"}},
		"no repository":                     {t.TempDir(), []string{"-base", "HEAD"}},
		"a flag that looks like a revision": {dir, []string{"-base", "--output=x"}},
	} {
		code, out, errText := run(t, tc.dir, []string{"ANTI_SLOP_MERGE_BASE="}, tc.args...)
		if code != 2 || out != "" || errText == "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want 2, nothing and a message", name, code, out, errText)
		}
	}
}
