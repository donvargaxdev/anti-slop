package features

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	hooksFile = ".anti-slop/hooks.gitconfig"
	hooksMod  = "module example.invalid/hooked\n\ngo 1.27\n"
	hooksMain = "package main\n\nfunc main() {}\n"
	// untidy is valid Go that gofmt rewrites.
	untidy = "package main\nfunc   untidy( ) {  }\n"
	tidy   = "package main\n\nfunc untidy() {}\n"
	// vetFlaw is valid Go that go vet rejects: a Printf verb the argument cannot satisfy.
	vetFlaw = "package main\n\nimport \"fmt\"\n\nfunc flawed() { fmt.Printf(\"%d\\n\", \"x\") }\n"
	vetFix  = "package main\n\nimport \"fmt\"\n\nfunc flawed() { fmt.Printf(\"%s\\n\", \"x\") }\n"
)

// gitOutcome runs Git in dir as gitIn does and returns what it printed and
// whether it succeeded, for a command that is expected to fail.
func gitOutcome(t *testing.T, dir string, args ...string) (string, bool) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=anti-slop features", "GIT_AUTHOR_EMAIL=features@localhost",
		"GIT_COMMITTER_NAME=anti-slop features", "GIT_COMMITTER_EMAIL=features@localhost")
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// hookProject is a Git project on main with a bare remote called origin, holding
// files in its first commit, on which init has run twice.
func hookProject(t *testing.T, bin string, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("the registered hooks are POSIX shell commands")
	}
	project, _ := layerFixture(t, files)
	gitIn(t, project, "switch", "-q", "main")
	remote := filepath.Join(t.TempDir(), "origin.git")
	gitIn(t, project, "init", "-q", "--bare", remote)
	gitIn(t, project, "remote", "add", "origin", remote)
	for range 2 {
		if run := runInit(t, bin, project); run.code != 0 {
			t.Fatalf("init exited %d:\n%s%s", run.code, run.stdout, run.stderr)
		}
	}
	return project
}

// effectiveIncludes are the local include.path values Git reads.
func effectiveIncludes(t *testing.T, project string) []string {
	t.Helper()
	out, _ := gitOutcome(t, project, "config", "--local", "--get-all", "include.path")
	return strings.Fields(out)
}

func TestInitNativeGoHooks(t *testing.T) {
	bin := rolesBinary(t)
	for _, tc := range []struct {
		name string
		run  func(*testing.T, string)
	}{
		{"the hooks file is included once and registers both events", hooksIncludedOnce},
		{"pre-commit formats the staged Go file and leaves an unstaged one alone", hooksFormatStaged},
		{"pre-commit refuses an unformatted file that also has unstaged changes", hooksRefusePartial},
		{"pre-commit refuses an unformatted staged blob whose worktree file is formatted", hooksRefuseStagedBlob},
		{"pre-commit refuses an unparseable staged blob whose worktree file parses", hooksRefuseUnparseableBlob},
		{"pre-push stops on a vet diagnostic and passes once it is fixed", hooksVetStopsPush},
		{"a project without a go.mod gets the events and no Go command", hooksWithoutGoMod},
		{"other hooks and settings survive init", hooksKeepOthers},
		{"a directory that is not a Git repository still gets the file", hooksOutsideGit},
		{"a work tree without the hooks file runs no hook, and the main checkout still does", hooksSkipWithoutFile},
	} {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, bin) })
	}
}

func hooksIncludedOnce(t *testing.T, bin string) {
	project := hookProject(t, bin, map[string]string{"go.mod": hooksMod, "main.go": hooksMain})
	includes := effectiveIncludes(t, project)
	want := filepath.ToSlash(filepath.Join(project, hooksFile))
	if len(includes) != 1 || !sameFile(t, includes[0], want) {
		t.Fatalf("local include.path is %q after two inits, want only %s", includes, want)
	}
	file := readProjectFile(t, project, hooksFile)
	requireAll(t, hooksFile, file, `[hook "anti-slop-pre-commit"]`, "event = pre-commit", "gofmt",
		`[hook "anti-slop-pre-push"]`, "event = pre-push", "go vet ./...")
	if got := strings.Count(file, "[hook "); got != 2 {
		t.Errorf("%s holds %d hooks after two inits, want 2:\n%s", hooksFile, got, file)
	}
	for event, name := range map[string]string{"pre-commit": "anti-slop-pre-commit", "pre-push": "anti-slop-pre-push"} {
		listed, _ := gitOutcome(t, project, "hook", "list", event)
		if strings.TrimSpace(listed) != name {
			t.Errorf("git hook list %s printed %q, want %q", event, listed, name)
		}
	}
	for _, script := range []string{".anti-slop/hooks.sh", ".githooks"} {
		requireNoFile(t, project, script)
	}
}

func hooksFormatStaged(t *testing.T, bin string) {
	project := hookProject(t, bin, map[string]string{"go.mod": hooksMod, "main.go": hooksMain, "other.go": tidy})
	writeProjectFile(t, project, "staged.go", untidy)
	writeProjectFile(t, project, "other.go", untidy)
	gitIn(t, project, "add", "staged.go")
	out, ok := gitOutcome(t, project, "commit", "-q", "-m", "format")
	if !ok {
		t.Fatalf("the commit was refused:\n%s", out)
	}
	if got := readProjectFile(t, project, "staged.go"); got != tidy {
		t.Errorf("the staged file was left as\n%s\nwant it formatted:\n%s", got, tidy)
	}
	if got := gitIn(t, project, "show", "HEAD:staged.go"); got != tidy {
		t.Errorf("the commit holds\n%s\nwant the formatted file", got)
	}
	if got := readProjectFile(t, project, "other.go"); got != untidy {
		t.Errorf("the unrelated file was rewritten to\n%s", got)
	}
	if got := strings.TrimSpace(gitIn(t, project, "diff", "--name-only")); got != "other.go" {
		t.Errorf("the unstaged changes are %q, want only other.go, still unstaged", got)
	}
}

func hooksRefusePartial(t *testing.T, bin string) {
	project := hookProject(t, bin, map[string]string{"go.mod": hooksMod, "main.go": hooksMain})
	writeProjectFile(t, project, "main.go", "package main\nfunc  main( ) {}\n")
	gitIn(t, project, "add", "main.go")
	writeProjectFile(t, project, "main.go", "package main\nfunc  main( ) {}\n// more\n")
	out, ok := gitOutcome(t, project, "commit", "-q", "-m", "partial")
	if ok || !strings.Contains(out, "main.go is not gofmt-formatted and has unstaged changes") {
		t.Errorf("the commit succeeded or was refused for another reason: %v\n%s", ok, out)
	}
	if got := readProjectFile(t, project, "main.go"); !strings.HasSuffix(got, "// more\n") {
		t.Errorf("the unstaged change was lost:\n%s", got)
	}
}

func hooksRefuseStagedBlob(t *testing.T, bin string) {
	project := hookProject(t, bin, map[string]string{"go.mod": hooksMod, "main.go": hooksMain})
	writeProjectFile(t, project, "main.go", "package main\nfunc  main( ) {}\n")
	gitIn(t, project, "add", "main.go")
	writeProjectFile(t, project, "main.go", "package main\n\nfunc main() {}\n// more\n")
	out, ok := gitOutcome(t, project, "commit", "-q", "-m", "partial")
	if ok || !strings.Contains(out, "main.go is not gofmt-formatted and has unstaged changes") {
		t.Errorf("the commit recorded the unformatted staged file or was refused for another reason: %v\n%s", ok, out)
	}
}

func hooksRefuseUnparseableBlob(t *testing.T, bin string) {
	project := hookProject(t, bin, map[string]string{"go.mod": hooksMod, "main.go": hooksMain})
	writeProjectFile(t, project, "main.go", "package main\nfunc main( {\n")
	gitIn(t, project, "add", "main.go")
	writeProjectFile(t, project, "main.go", "package main\n\nfunc main() {}\n// more\n")
	out, ok := gitOutcome(t, project, "commit", "-q", "-m", "broken")
	if ok || !strings.Contains(out, "gofmt failed on its staged version") {
		t.Errorf("the commit recorded the unparseable staged file or was refused for another reason: %v\n%s", ok, out)
	}
}

func hooksVetStopsPush(t *testing.T, bin string) {
	project := hookProject(t, bin, map[string]string{"go.mod": hooksMod, "main.go": hooksMain})
	writeProjectFile(t, project, "flawed.go", vetFlaw)
	gitIn(t, project, "add", "flawed.go")
	gitIn(t, project, "commit", "-q", "-m", "flawed")
	out, ok := gitOutcome(t, project, "push", "-q", "origin", "main")
	if ok || !strings.Contains(out, "flawed.go") {
		t.Fatalf("the push succeeded or did not name the diagnostic: %v\n%s", ok, out)
	}
	if refs, _ := gitOutcome(t, project, "ls-remote", "--heads", "origin"); strings.TrimSpace(refs) != "" {
		t.Errorf("the refused push still reached the remote:\n%s", refs)
	}
	writeProjectFile(t, project, "flawed.go", vetFix)
	gitIn(t, project, "add", "flawed.go")
	gitIn(t, project, "commit", "-q", "-m", "fix")
	if out, ok := gitOutcome(t, project, "push", "-q", "origin", "main"); !ok {
		t.Fatalf("the push of the corrected project was refused:\n%s", out)
	}
	if refs, _ := gitOutcome(t, project, "ls-remote", "--heads", "origin"); !strings.Contains(refs, "refs/heads/main") {
		t.Errorf("the push did not reach the remote:\n%s", refs)
	}
}

func hooksWithoutGoMod(t *testing.T, bin string) {
	project := hookProject(t, bin, map[string]string{"README.md": "# Docs\n\nProse only.\n"})
	if includes := effectiveIncludes(t, project); len(includes) != 1 {
		t.Fatalf("local include.path is %q after two inits, want one", includes)
	}
	file := readProjectFile(t, project, hooksFile)
	requireAll(t, hooksFile, file, `[hook "anti-slop-pre-commit"]`, "event = pre-commit",
		`[hook "anti-slop-pre-push"]`, "event = pre-push")
	for _, goCommand := range []string{"gofmt", "go vet", "*.go"} {
		if strings.Contains(file, goCommand) {
			t.Errorf("%s registers a Go command, %q:\n%s", hooksFile, goCommand, file)
		}
	}
	writeProjectFile(t, project, "NOTES.md", "More prose.\n")
	gitIn(t, project, "add", "NOTES.md")
	if out, ok := gitOutcome(t, project, "commit", "-q", "-m", "notes"); !ok {
		t.Fatalf("the pre-commit hook failed in a project without Go:\n%s", out)
	}
	if out, ok := gitOutcome(t, project, "push", "-q", "origin", "main"); !ok {
		t.Fatalf("the pre-push hook failed in a project without Go:\n%s", out)
	}
}

func hooksKeepOthers(t *testing.T, bin string) {
	project, _ := layerFixture(t, map[string]string{"go.mod": hooksMod, "main.go": hooksMain})
	mine := "# my hooks\n[hook \"mine\"]\n\tevent = pre-commit\n\tcommand = true\n[core]\n\tabbrev = 12\n"
	writeProjectFile(t, project, hooksFile, mine)
	gitIn(t, project, "config", "--local", "hook.local.event", "pre-push")
	gitIn(t, project, "config", "--local", "hook.local.command", "true")
	gitIn(t, project, "config", "--local", "include.path", "/dev/null/elsewhere.gitconfig")
	for range 2 {
		if run := runInit(t, bin, project); run.code != 0 {
			t.Fatalf("init exited %d:\n%s%s", run.code, run.stdout, run.stderr)
		}
	}
	file := readProjectFile(t, project, hooksFile)
	if !strings.HasPrefix(file, mine) {
		t.Errorf("init changed the settings the file held:\n%s", file)
	}
	requireAll(t, hooksFile, file, `[hook "anti-slop-pre-commit"]`, `[hook "anti-slop-pre-push"]`)
	if got := strings.Count(file, "[hook "); got != 3 {
		t.Errorf("%s holds %d hooks, want its own two and the other:\n%s", hooksFile, got, file)
	}
	if got := gitIn(t, project, "config", "--local", "hook.local.command"); strings.TrimSpace(got) != "true" {
		t.Errorf("the local hook command is %q", got)
	}
	if got := effectiveIncludes(t, project); len(got) != 2 || got[0] != "/dev/null/elsewhere.gitconfig" {
		t.Errorf("local include.path is %q, want the earlier one and the hooks file", got)
	}
	listed, _ := gitOutcome(t, project, "hook", "list", "pre-commit")
	requireAll(t, "git hook list pre-commit", listed, "anti-slop-pre-commit", "mine")
}

func hooksOutsideGit(t *testing.T, bin string) {
	project := t.TempDir()
	writeProjectFile(t, project, "go.mod", hooksMod)
	writeProjectFile(t, project, "main.go", hooksMain)
	if run := runInit(t, bin, project); run.code != 0 {
		t.Fatalf("init exited %d:\n%s%s", run.code, run.stdout, run.stderr)
	}
	requireAll(t, hooksFile, readProjectFile(t, project, hooksFile), "event = pre-commit", "event = pre-push")
}

// sameFile is whether two paths name the same file, whatever links lead to it.
func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	first, err := os.Stat(filepath.FromSlash(a))
	if err != nil {
		return false
	}
	second, err := os.Stat(filepath.FromSlash(b))
	return err == nil && os.SameFile(first, second)
}

// hooksSkipWithoutFile has the tools fail, as in a checkout that lacks them: the
// main checkout's hooks fail with them, and those of a work tree on a branch
// without the hooks file, which reads the same shared configuration, do nothing.
func hooksSkipWithoutFile(t *testing.T, bin string) {
	project := hookProject(t, bin, map[string]string{"go.mod": hooksMod, "main.go": hooksMain})
	other := filepath.Join(t.TempDir(), "other")
	gitIn(t, project, "worktree", "add", "-q", "--orphan", "-b", "other-root", other)
	tools := t.TempDir()
	failing := "#!/bin/sh\nexit 1\n"
	for _, name := range []string{"mise", "go"} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(failing), 0o700); err != nil { //nolint:gosec // a stand-in tool the test runs
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, event := range []string{"pre-commit", "pre-push"} {
		if out, ok := gitOutcome(t, other, "hook", "run", event); !ok {
			t.Errorf("%s ran in a work tree without %s:\n%s", event, hooksFile, out)
		}
		if out, ok := gitOutcome(t, project, "hook", "run", event); ok {
			t.Errorf("%s passed in the main checkout though its tools fail:\n%s", event, out)
		}
	}
}
