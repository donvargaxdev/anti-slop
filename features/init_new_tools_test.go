package features

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	// newToolsKey and newToolsPin are what init pins: the anti-slop that wrote the
	// configuration, which the harness stamps with stampedVersion.
	newToolsKey = "go:github.com/donvargaxdev/anti-slop/cmd/anti-slop"
	newToolsPin = stampedVersion
	// newToolsProgram is the program the change adds, and newToolsRecord the decision
	// record that clears it.
	newToolsProgram = "tools/bin/check-things"
	newToolsRecord  = "docs/decisions/0001-check-things.md"
)

// newToolsLint runs the generated runner of the report as the lint task does: the task
// exports the merge base it gives the diff, which is the base here, and the pinned anti-slop
// is the one built for the test, put first on the PATH. Reviewdog only filters what the
// runner prints to the changed lines, so the runner's own command line is what runs.
func newToolsLint(t *testing.T, bin, project, base string) lintRun {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("the generated runner is a POSIX shell command")
	}
	cmd := exec.CommandContext(t.Context(), "sh", "-c", runnerCommand(t, readProjectFile(t, project, ".reviewdog.yml"), "new-tools"))
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "ANTI_SLOP_MERGE_BASE="+base, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run := lintRun{}
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("the runner did not run: %v", err)
		}
		run.code = exit.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
}

func TestInitReportsNewTools(t *testing.T) {
	bin := rolesBinary(t)
	// A repository with no go.mod and no Go source: its only language is prose.
	project := t.TempDir()
	gitIn(t, project, "init", "-q")
	writeProjectFile(t, project, "README.md", "# Fixture\n")
	result, code := initRoles(t, bin, project)
	if code != 0 {
		t.Fatalf("init exited %d with %+v", code, result)
	}
	if _, err := os.Stat(filepath.Join(project, "go.mod")); err == nil {
		t.Fatal("the fixture has a go.mod")
	}

	requireAll(t, "mise.toml", readProjectFile(t, project, "mise.toml"), `"`+newToolsKey+`" = "`+newToolsPin+`"`,
		"export ANTI_SLOP_MERGE_BASE=$merge_base\nexec reviewdog -conf .reviewdog.yml -diff=\"git diff $merge_base\"")
	requireAll(t, "mise.lock", readProjectFile(t, project, "mise.lock"),
		`[[tools."`+newToolsKey+`"]]`, `version = "`+newToolsPin+`"`)
	requireAll(t, ".reviewdog.yml", readProjectFile(t, project, ".reviewdog.yml"),
		"  new-tools:\n", `cmd: anti-slop new-tools --base "$ANTI_SLOP_MERGE_BASE"`, `"%f: new-tools: %m"`)
	_ = filepath.WalkDir(filepath.Join(project, ".anti-slop"), func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.Contains(entry.Name(), "new-tools") {
			t.Errorf("init wrote the report into a script under .anti-slop: %s", path)
		}
		return nil
	})

	gitIn(t, project, "add", "--", ".")
	gitIn(t, project, "commit", "-q", "-m", "base")
	gitIn(t, project, "tag", "base")

	writeProjectFile(t, project, newToolsProgram, "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(filepath.Join(project, filepath.FromSlash(newToolsProgram)), 0o700); err != nil {
		t.Fatal(err)
	}
	gitIn(t, project, "add", "--", newToolsProgram)
	gitIn(t, project, "commit", "-q", "-m", "add a program")
	run := newToolsLint(t, bin, project, "base")
	requireAll(t, "the lint task's findings", run.stdout, newToolsProgram+": new-tools: ")
	if run.code != 0 {
		t.Errorf("the report exited %d for a finding, want 0\n%s%s", run.code, run.stdout, run.stderr)
	}

	writeProjectFile(t, project, newToolsRecord,
		"# Use a local check\n\n## Upstream tools considered\n\n- ShellCheck\n\n## Why they do not fit\n\nShellCheck reads shell syntax and cannot compare commits.\n")
	gitIn(t, project, "add", "--", newToolsRecord)
	gitIn(t, project, "commit", "-q", "-m", "record the decision")
	run = newToolsLint(t, bin, project, "base")
	if run.code != 0 || run.stdout != "" {
		t.Errorf("after the decision record the report exited %d and printed %q, stderr %q", run.code, run.stdout, run.stderr)
	}
}
