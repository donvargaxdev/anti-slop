package features

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const coverageModule = "example.invalid/coverage"

// coverageFixture is a module of two packages: well holds one statement and its test runs it,
// and poor holds five statements of which its test runs the one in Covered, 20%.
func coverageFixture(extra map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":         "module " + coverageModule + "\n\ngo 1.27\n",
		"well/w.go":      "package well\n\nfunc Run() int { return 1 }\n",
		"well/w_test.go": "package well\n\nimport \"testing\"\n\nfunc TestRun(t *testing.T) { Run() }\n",
		"poor/p.go": "package poor\n\nvar sink int\n\nfunc Covered() { sink++ }\n\n" +
			"func Uncovered() {\n\tsink++\n\tsink++\n\tsink++\n\tsink++\n}\n",
		"poor/p_test.go": "package poor\n\nimport \"testing\"\n\nfunc TestCovered(t *testing.T) { Covered() }\n",
	}
	for name, content := range extra {
		files[name] = content
	}
	return files
}

// taskRuns is the run lines of the tasks of the generated mise.toml, by task name, each as
// written: a task that opens a multi-line string holds the line that opens it.
func taskRuns(t *testing.T, manifest string) map[string]string {
	t.Helper()
	runs := map[string]string{}
	task := ""
	header := regexp.MustCompile(`^\[tasks\.([a-z-]+)\]$`)
	for line := range strings.Lines(manifest) {
		line = strings.TrimRight(line, "\n")
		if match := header.FindStringSubmatch(line); match != nil {
			task = match[1]
			continue
		}
		if strings.HasPrefix(line, "[") {
			task = ""
		}
		if run, found := strings.CutPrefix(line, "run = "); found && task != "" {
			runs[task] = run
		}
	}
	return runs
}

// runTask runs the command line of the generated task in the project as mise runs a task,
// through a shell, and gives what it printed together.
func runTask(t *testing.T, project, task string) (string, int) {
	t.Helper()
	run, found := taskRuns(t, readProjectFile(t, project, "mise.toml"))[task]
	if !found || !strings.HasPrefix(run, `"`) || !strings.HasSuffix(run, `"`) || strings.HasPrefix(run, `"""`) {
		t.Fatalf("the task %q is not a one-line run: %q", task, run)
	}
	cmd := exec.CommandContext(t.Context(), "sh", "-c", strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(run[1:len(run)-1]))
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "GOFLAGS=-count=1", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	exit, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("the task did not run: %v\n%s", err, out)
	}
	return string(out), exit.ExitCode()
}

// TestInitWritesNoScripts runs init over a Go module and checks what it wrote: no script under
// .anti-slop, and the tasks of the checks it plugs in are each one line.
func TestInitWritesNoScripts(t *testing.T) {
	bin := rolesBinary(t)
	project := writeFixture(t, coverageFixture(nil))
	result, code := initRoles(t, bin, project)
	if code != 0 || result.Roles == nil || !result.Roles.Coverage || !result.Roles.Vulncheck {
		t.Fatalf("init exited %d with roles %+v, want 0 with the coverage task and the vulnerability check", code, result.Roles)
	}
	err := filepath.WalkDir(filepath.Join(project, ".anti-slop"), func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(name, ".sh") {
			t.Errorf("init wrote the script %s", name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".anti-slop/coverage.sh", ".anti-slop/govulncheck.sh", ".testcoverage.yml", ".anti-slop/coverage-floors.txt"} {
		requireNoFile(t, project, name)
	}
	runs := taskRuns(t, readProjectFile(t, project, "mise.toml"))
	for task, want := range map[string]string{
		"coverage": `"go test -cover ./..."`,
		"notices":  `"GOROOT=$(go env GOROOT) go-licenses save ./... --save_path third_party/licenses --force --ignore ` + coverageModule + `"`,
	} {
		if runs[task] != want {
			t.Errorf("the task %s runs %s, want the one line %s", task, runs[task], want)
		}
	}
	manifest := readProjectFile(t, project, "mise.toml")
	requireAll(t, "mise.toml", manifest, `"go:golang.org/x/vuln/cmd/govulncheck" = "`+vulnVersion+`"`)
	if strings.Contains(manifest, "go-test-coverage") || strings.Contains(manifest, "h1:12VaqnI9kJfqwRoPptxoqsUhQtdfrSbdksT7X/KY/sc=") {
		t.Errorf("mise.toml pins what only the scripts used:\n%s", manifest)
	}
	requireAll(t, ".reviewdog.yml", readProjectFile(t, project, ".reviewdog.yml"), "    cmd: govulncheck ./...")
}

func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	project := t.TempDir()
	for name, content := range files {
		writeProjectFile(t, project, name, content)
	}
	return project
}

// TestInitGoCoverageReport runs the generated coverage task: it prints a package below 80%
// and still passes, and a failing test fails it.
func TestInitGoCoverageReport(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("a package below 80% is printed and the task passes", func(t *testing.T) {
		project := writeFixture(t, coverageFixture(nil))
		if _, code := initRoles(t, bin, project, "--roles", "domain=poor", "--roles", "adapters=well"); code != 0 {
			t.Fatalf("init exited %d", code)
		}
		out, code := runTask(t, project, "coverage")
		if code != 0 {
			t.Fatalf("the coverage task exited %d for a package below 80%%:\n%s", code, out)
		}
		requireAll(t, "the report", out, coverageModule+"/poor", "coverage: 20.0% of statements", coverageModule+"/well", "coverage: 100.0% of statements")
	})
	t.Run("a failing test fails the task", func(t *testing.T) {
		project := writeFixture(t, coverageFixture(map[string]string{
			"well/w_test.go": "package well\n\nimport \"testing\"\n\nfunc TestRun(t *testing.T) { t.Fatal(\"broken\") }\n",
		}))
		initRoles(t, bin, project)
		out, code := runTask(t, project, "coverage")
		if code == 0 {
			t.Errorf("the coverage task passed with a failing test:\n%s", out)
		}
		requireAll(t, "the report", out, "broken")
	})
	t.Run("a project without a go.mod gets no coverage task", func(t *testing.T) {
		project := writeFixture(t, map[string]string{"main.go": vulnBase})
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || result.Roles.Coverage {
			t.Fatalf("init exited %d with roles %+v, want 0 and no coverage task", code, result.Roles)
		}
		if got := readProjectFile(t, project, "mise.toml"); strings.Contains(got, "coverage") {
			t.Errorf("mise.toml names coverage in a project without a go.mod:\n%s", got)
		}
	})
}
