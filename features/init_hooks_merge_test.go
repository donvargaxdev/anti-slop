package features

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	hooksBanner = "# Written by anti-slop init. Git runs the hooks named anti-slop-pre-commit and\n" +
		"# anti-slop-pre-push (Git 2.54 or later); init rewrites those two and keeps the rest.\n"
	// secretScan is the command every project registers before a commit.
	secretScan = "mise exec -- gitleaks git --staged --redact --verbose --no-banner --no-color"
	// guard starts every command: a checkout without the hooks file does nothing.
	guard = "test -f .anti-slop/hooks.gitconfig || exit 0; "
	// noGoHooks are the two hooks of a project with no Go command.
	noGoHooks = "[hook \"anti-slop-pre-commit\"]\n\tevent = pre-commit\n\tcommand = \"" + guard + secretScan + " #\"\n" +
		"[hook \"anti-slop-pre-push\"]\n\tevent = pre-push\n\tcommand = \"" + guard + ": #\"\n"
	docsReadme = "# Docs\n\nProse only.\n"
)

func docsProject(t *testing.T, hooks *string) string {
	t.Helper()
	project := t.TempDir()
	writeProjectFile(t, project, "README.md", docsReadme)
	if hooks != nil {
		writeProjectFile(t, project, hooksFile, *hooks)
	}
	return project
}

func mustInit(t *testing.T, bin, project string) {
	t.Helper()
	if run := runInit(t, bin, project); run.code != 0 {
		t.Fatalf("init exited %d:\n%s%s", run.code, run.stdout, run.stderr)
	}
}

func TestInitHooksFileIsNewOrMerged(t *testing.T) {
	bin := rolesBinary(t)
	empty := ""
	for name, tc := range map[string]struct {
		existing *string
		want     string
	}{
		"a new file":        {nil, hooksBanner + noGoHooks},
		"an empty file":     {&empty, hooksBanner + noGoHooks},
		"an unterminated":   {ptr("[core]\n\tabbrev = 12"), "[core]\n\tabbrev = 12\n" + noGoHooks},
		"one already right": {ptr(noGoHooks), noGoHooks},
		"others in place": {
			ptr("# mine\n[hook \"mine\"]\n\tevent = pre-commit\n\tcommand = true\n" +
				"[Hook \"anti-slop-pre-commit\"] # stale\n\tevent = pre-push\n\tcommand = \"old \\\n[hook \\\"anti-slop-pre-push\\\"]\"\n" +
				"[core]\n\tabbrev = 12\n[hook \"anti-slop-pre-commit\"]\n\tcommand = duplicate\n"),
			"# mine\n[hook \"mine\"]\n\tevent = pre-commit\n\tcommand = true\n" +
				"[hook \"anti-slop-pre-commit\"]\n\tevent = pre-commit\n\tcommand = \"" + guard + secretScan + " #\"\n" +
				"[core]\n\tabbrev = 12\n" +
				"[hook \"anti-slop-pre-push\"]\n\tevent = pre-push\n\tcommand = \"" + guard + ": #\"\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			project := docsProject(t, tc.existing)
			for range 2 {
				mustInit(t, bin, project)
				if got := readProjectFile(t, project, hooksFile); got != tc.want {
					t.Fatalf("the file is\n%s\nwant\n%s", got, tc.want)
				}
			}
		})
	}
}

func ptr(s string) *string { return &s }

func TestInitHooksFileReplacesCommandsOfALanguageThatWentAway(t *testing.T) {
	bin := rolesBinary(t)
	project := t.TempDir()
	writeProjectFile(t, project, "go.mod", hooksMod)
	writeProjectFile(t, project, "main.go", hooksMain)
	mustInit(t, bin, project)
	requireAll(t, hooksFile, readProjectFile(t, project, hooksFile), "gofmt", "go vet ./... #")
	previous := readProjectFile(t, project, hooksFile)
	project = docsProject(t, &previous)
	mustInit(t, bin, project)
	if got, want := readProjectFile(t, project, hooksFile), hooksBanner+noGoHooks; got != want {
		t.Errorf("the file is\n%s\nwant\n%s", got, want)
	}
}

func TestInitHooksCommandsReachGitWhole(t *testing.T) {
	bin := rolesBinary(t)
	project := t.TempDir()
	writeProjectFile(t, project, "go.mod", hooksMod)
	writeProjectFile(t, project, "main.go", hooksMain)
	mustInit(t, bin, project)
	read := func(name string) string {
		out, ok := gitOutcome(t, project, "config", "--file", hooksFile, "--get", "hook."+name+".command")
		if !ok {
			t.Fatalf("git cannot read the command of %s:\n%s", name, out)
		}
		return strings.TrimSuffix(out, "\n")
	}
	if got := read("anti-slop-pre-push"); got != guard+"go vet ./... #" {
		t.Errorf("the pre-push command is %q", got)
	}
	requireAll(t, "the pre-commit command", read("anti-slop-pre-commit"),
		`-- '*.go' | xargs -0 sh -c 'for f; do if git diff --quiet -- "$f"; then gofmt -w -- "$f"`, `out=$(git cat-file blob ":0:$f" | gofmt -l 2>&1) ||`, "' sh && "+secretScan+" #")
}

func TestInitHooksRegisterGoCommandsOnlyForAGoModuleWithGoFiles(t *testing.T) {
	bin := rolesBinary(t)
	for name, files := range map[string]map[string]string{
		"Go files without a go.mod":  {"a.go": "package a\n"},
		"a go.mod without Go files":  {"go.mod": hooksMod, "README.md": docsReadme},
		"prose and Go but no go.mod": {"a.go": "package a\n", "README.md": docsReadme},
	} {
		t.Run(name, func(t *testing.T) {
			project := t.TempDir()
			for file, content := range files {
				writeProjectFile(t, project, file, content)
			}
			mustInit(t, bin, project)
			if got := readProjectFile(t, project, hooksFile); got != hooksBanner+noGoHooks {
				t.Errorf("the file registers a Go command:\n%s", got)
			}
		})
	}
}

func TestInitHooksFileRefusals(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("a directory in place of the file", func(t *testing.T) {
		project := docsProject(t, nil)
		if err := os.MkdirAll(filepath.Join(project, hooksFile), 0o750); err != nil {
			t.Fatal(err)
		}
		run := runInit(t, bin, project)
		requireAll(t, "init's output", run.stdout+run.stderr, "must be a regular file")
		if run.code != 82 {
			t.Errorf("init exited %d, want 82", run.code)
		}
	})
	t.Run("a file in place of the folder", func(t *testing.T) {
		project := docsProject(t, nil)
		writeProjectFile(t, project, ".anti-slop", "x")
		run := runInit(t, bin, project)
		requireAll(t, "init's output", run.stdout+run.stderr, ".anti-slop must be a project directory")
		if run.code != 82 {
			t.Errorf("init exited %d, want 82", run.code)
		}
	})
	t.Run("a file that cannot be read", func(t *testing.T) {
		project := docsProject(t, ptr(noGoHooks))
		path := filepath.Join(project, hooksFile)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
		if _, err := os.ReadFile(path); err == nil {
			t.Skip("the file is readable whatever its mode, as for root")
		}
		if run := runInit(t, bin, project); run.code != 82 {
			t.Errorf("init exited %d, want 82:\n%s%s", run.code, run.stdout, run.stderr)
		}
	})
}

// initWith runs init in dir with extra environment and returns its exit code.
func initWith(t *testing.T, bin, dir string, env ...string) int {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, "init")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0
}

func gitRepository(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	return dir
}

func TestInitHooksIncludeIsLeftWhereItBelongs(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("the relative form counts as included", func(t *testing.T) {
		project := gitRepository(t)
		writeProjectFile(t, project, "README.md", docsReadme)
		gitIn(t, project, "config", "--local", "--add", "include.path", "../"+hooksFile)
		mustInit(t, bin, project)
		if got := effectiveIncludes(t, project); len(got) != 1 {
			t.Errorf("local include.path is %q, want only the earlier one", got)
		}
	})
	t.Run("a subdirectory of a work tree is not its top", func(t *testing.T) {
		repo := gitRepository(t)
		sub := filepath.Join(repo, "sub")
		writeProjectFile(t, sub, "README.md", docsReadme)
		mustInit(t, bin, sub)
		if got := effectiveIncludes(t, repo); len(got) != 0 {
			t.Errorf("local include.path is %q, want none", got)
		}
		requireAll(t, hooksFile, readProjectFile(t, sub, hooksFile), "event = pre-commit")
	})
	t.Run("the caller's Git variables do not choose the repository", func(t *testing.T) {
		project, other := gitRepository(t), gitRepository(t)
		writeProjectFile(t, project, "README.md", docsReadme)
		if code := initWith(t, bin, project, "GIT_DIR="+filepath.Join(other, ".git"), "GIT_WORK_TREE="+other); code != 0 {
			t.Fatalf("init exited %d", code)
		}
		if got := effectiveIncludes(t, other); len(got) != 0 {
			t.Errorf("the other repository took include.path %q", got)
		}
		if got := effectiveIncludes(t, project); len(got) != 1 {
			t.Errorf("the project took include.path %q, want one", got)
		}
	})
	t.Run("a Git directory that cannot be written fails init", func(t *testing.T) {
		project := gitRepository(t)
		writeProjectFile(t, project, "README.md", docsReadme)
		git := filepath.Join(project, ".git")
		if err := os.Chmod(git, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(git, 0o700) })
		if err := os.WriteFile(filepath.Join(git, "probe"), nil, 0o600); err == nil {
			t.Skip("the directory is writable whatever its mode, as for root")
		}
		if code := initWith(t, bin, project); code == 0 {
			t.Error("init succeeded though it could not include the file")
		}
	})
}
