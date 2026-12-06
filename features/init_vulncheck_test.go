package features

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

const (
	vulnModule = "example.invalid/vulnapp"
	// vulnDependency is the module the advisory names: v1.0.0 has the flaw, v1.0.1 fixes it.
	vulnDependency = "example.invalid/vuln"
	vulnAdvisory   = "GO-2026-0001"
	// vulnVersion is what init pins: the module of govulncheck.
	vulnVersion = "1.9.0"
)

// vulnBase is the commit the change is judged against: a module that calls no dependency.
const vulnBase = "package main\n\nfunc main() {}\n"

// vulnCall is the change: main calls the one function the advisory names, on its fifth line.
const vulnCall = "package main\n\nimport \"" + vulnDependency + "\"\n\n" +
	"func main() { _ = vuln.Parse(\"x\") }\n"

// vulnReleases are the versions of the dependency the file proxy serves, each with the
// function the advisory names.
var vulnReleases = []string{"v1.0.0", "v1.0.1"}

const vulnAdvisoryJSON = `{"schema_version":"1.3.1","id":"` + vulnAdvisory + `","modified":"2026-01-01T00:00:00Z",` +
	`"published":"2026-01-01T00:00:00Z","summary":"Parse mishandles input in ` + vulnDependency + `",` +
	`"details":"Parse mishandles input.","affected":[{"package":{"name":"` + vulnDependency + `","ecosystem":"Go"},` +
	`"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"1.0.1"}]}],` +
	`"ecosystem_specific":{"imports":[{"path":"` + vulnDependency + `","symbols":["Parse"]}]}}],` +
	`"references":[{"type":"ADVISORY","url":"https://example.invalid/` + vulnAdvisory + `"}],` +
	`"database_specific":{"url":"https://pkg.go.dev/vuln/` + vulnAdvisory + `"}}`

var builtVulncheck struct {
	once sync.Once
	root string
	bin  string
	err  error
}

// vulncheckToolDir is the folder of a govulncheck to put on the PATH: the one the PATH has,
// which mise install --locked puts there, and else the pinned module built from the module
// cache or the module proxy.
func vulncheckToolDir(t *testing.T) string {
	t.Helper()
	if found, err := exec.LookPath("govulncheck"); err == nil {
		return filepath.Dir(found)
	}
	builtVulncheck.once.Do(func() {
		builtVulncheck.root, builtVulncheck.bin, builtVulncheck.err = buildVulncheck(t.Context())
	})
	if builtVulncheck.err != nil {
		t.Skipf("govulncheck %s is not on the PATH and cannot be built: %v", vulnVersion, builtVulncheck.err)
	}
	return builtVulncheck.bin
}

// buildVulncheck builds the pinned govulncheck in a module of its own, so the project
// under test and this module's go.mod are left alone. With the module proxy off, as in a
// sandbox, it reads the module cache and trusts it.
func buildVulncheck(ctx context.Context) (string, string, error) {
	dir, err := os.MkdirTemp("", "anti-slop-govulncheck-")
	if err != nil {
		return "", "", err
	}
	module := "module tool\n\ngo 1.27\n\nrequire golang.org/x/vuln v" + vulnVersion + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(module), 0o600); err != nil {
		return dir, "", err
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(dir, "bin", "govulncheck"),
		"golang.org/x/vuln/cmd/govulncheck")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local")
	if proxy, err := exec.CommandContext(ctx, "go", "env", "GOPROXY").Output(); err == nil && strings.TrimSpace(string(proxy)) == "off" {
		cmd.Env = append(cmd.Env, "GOSUMDB=off")
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return dir, "", fmt.Errorf("%w\n%s", err, out)
	}
	return dir, filepath.Join(dir, "bin"), nil
}

// vulnWorld is what the scan reads besides the project: a vulnerability database and a
// module proxy, both folders of files, and the environment that points the tools at them.
type vulnWorld struct {
	env []string
	// db is where the advisories are. The generated command reads govulncheck's default
	// database, so the one change a fixture makes to it is the -db flag.
	db string
}

func newVulnWorld(t *testing.T) vulnWorld {
	t.Helper()
	root := t.TempDir()
	writeVulnDatabase(t, filepath.Join(root, "db"))
	writeVulnProxy(t, filepath.Join(root, "proxy"))
	return vulnWorld{db: fileURL(filepath.Join(root, "db")), env: []string{
		"GOPROXY=" + fileURL(filepath.Join(root, "proxy")),
		"GOSUMDB=off",
		"GOFLAGS=-modcacherw",
		"GOMODCACHE=" + filepath.Join(root, "modcache"),
		"GOWORK=off",
		"GOTOOLCHAIN=auto",
		"PATH=" + vulncheckToolDir(t) + string(os.PathListSeparator) + os.Getenv("PATH"),
	}}
}

func fileURL(dir string) string {
	return "file://" + filepath.ToSlash(dir)
}

// writeVulnDatabase writes the database in the layout govulncheck reads: an index of the
// modules and the advisories, and the advisory itself.
func writeVulnDatabase(t *testing.T, dir string) {
	t.Helper()
	for name, content := range map[string]string{
		"index/db.json":                `{"modified":"2026-01-01T00:00:00Z"}`,
		"index/modules.json":           `[{"path":"` + vulnDependency + `","vulns":[{"id":"` + vulnAdvisory + `","modified":"2026-01-01T00:00:00Z","fixed":"1.0.1"}]}]`,
		"index/vulns.json":             `[{"id":"` + vulnAdvisory + `","modified":"2026-01-01T00:00:00Z"}]`,
		"ID/" + vulnAdvisory + ".json": vulnAdvisoryJSON,
	} {
		writeProjectFile(t, dir, name, content)
	}
}

// writeVulnProxy writes a module proxy that serves each release of the dependency.
func writeVulnProxy(t *testing.T, dir string) {
	t.Helper()
	versions := dir + "/" + vulnDependency + "/@v"
	for _, version := range vulnReleases {
		mod := "module " + vulnDependency + "\n\ngo 1.27\n"
		var archive bytes.Buffer
		zipped := zip.NewWriter(&archive)
		for name, content := range map[string]string{
			"go.mod": mod,
			"v.go":   "package vuln\n\nfunc Parse(s string) string { return s }\n",
		} {
			w, err := zipped.Create(vulnDependency + "@" + version + "/" + name)
			if err == nil {
				_, err = w.Write([]byte(content))
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := zipped.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(versions, 0o750); err != nil {
			t.Fatal(err)
		}
		for suffix, content := range map[string][]byte{
			".mod":  []byte(mod),
			".info": []byte(`{"Version":"` + version + `","Time":"2026-01-01T00:00:00Z"}`),
			".zip":  archive.Bytes(),
		} {
			if err := os.WriteFile(filepath.Join(versions, version+suffix), content, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	writeProjectFile(t, versions, "list", strings.Join(vulnReleases, "\n")+"\n")
}

// goVersion is the toolchain the tests run with, as a toolchain directive names it.
func goVersion(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOVERSION").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// vulnProject is a Git project with a go.mod that names toolchain, committed on main
// without the dependency, and the name of that commit. The work goes on a branch after it.
func vulnProject(t *testing.T, toolchain string) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("the generated runner is a POSIX shell command line")
	}
	gomod := "module " + vulnModule + "\n\ngo 1.27\n"
	if toolchain != "" {
		gomod += "\ntoolchain " + toolchain + "\n"
	}
	return layerFixture(t, map[string]string{"go.mod": gomod, "main.go": vulnBase})
}

// requireDependency makes the project's go.mod require the dependency at version, and
// commits it with the call, as the change under review. go mod tidy writes the checksums.
func requireDependency(t *testing.T, world vulnWorld, project, version string) {
	t.Helper()
	writeProjectFile(t, project, "main.go", vulnCall)
	for _, args := range [][]string{
		{"mod", "edit", "-require=" + vulnDependency + "@" + version},
		{"mod", "tidy"},
	} {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = project
		cmd.Env = append(os.Environ(), world.env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	gitIn(t, project, "add", "go.mod", "go.sum", "main.go")
	gitIn(t, project, "commit", "-q", "-m", "change")
}

// withDatabase is the generated .reviewdog.yml with the fixture's database named in the
// govulncheck command.
func withDatabase(t *testing.T, world vulnWorld, project string) string {
	t.Helper()
	config := readProjectFile(t, project, ".reviewdog.yml")
	changed := strings.Replace(config, "cmd: govulncheck ./...", "cmd: govulncheck -db "+world.db+" ./...", 1)
	if changed == config {
		t.Fatalf(".reviewdog.yml does not run govulncheck over ./...:\n%s", config)
	}
	return changed
}

// runnerCommand is the command line the configuration gives the runner.
func runnerCommand(t *testing.T, config, runner string) string {
	t.Helper()
	_, rest, found := strings.Cut(config, "  "+runner+":\n")
	if !found {
		t.Fatalf(".reviewdog.yml has no runner %q", runner)
	}
	for line := range strings.Lines(rest) {
		if command, isCmd := strings.CutPrefix(strings.TrimSpace(line), "cmd: "); isCmd {
			return command
		}
	}
	t.Fatalf("the runner %q has no cmd", runner)
	return ""
}

type lintRun struct {
	stdout, stderr string
	code           int
}

// lintGovulncheck runs the generated lint task's vulnerability check as the task does,
// through Reviewdog over the changes since base when it is installed. Without Reviewdog it
// runs the runner's command line itself, which is all the task adds a filter of changed
// lines to.
func lintGovulncheck(t *testing.T, world vulnWorld, project, base string) lintRun {
	t.Helper()
	var cmd *exec.Cmd
	config := withDatabase(t, world, project)
	if _, err := exec.LookPath("reviewdog"); err == nil {
		path := filepath.Join(t.TempDir(), "reviewdog.yml")
		if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd = exec.CommandContext(t.Context(), "reviewdog", "-conf", path, "-runners=govulncheck",
			"-diff=git diff "+base, "-reporter=local")
	} else {
		cmd = exec.CommandContext(t.Context(), "sh", "-c", runnerCommand(t, config, "govulncheck"))
	}
	cmd.Dir = project
	cmd.Env = append(os.Environ(), world.env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run := lintRun{}
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("the lint task did not run: %v", err)
		}
		run.code = exit.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
}

func TestInitGoVulnerabilityCheck(t *testing.T) {
	bin := rolesBinary(t)
	world := newVulnWorld(t)
	local := goVersion(t)
	t.Run("init pins the tool and wires the check", func(t *testing.T) {
		project, _ := vulnProject(t, local)
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || !result.Roles.Vulncheck {
			t.Fatalf("init exited %d with roles %+v, want 0 and the vulnerability check", code, result.Roles)
		}
		requireAll(t, "mise.toml", readProjectFile(t, project, "mise.toml"),
			`"go:golang.org/x/vuln/cmd/govulncheck" = "`+vulnVersion+`"`)
		requireAll(t, "mise.lock", readProjectFile(t, project, "mise.lock"),
			`[[tools."go:golang.org/x/vuln/cmd/govulncheck"]]`, `version = "`+vulnVersion+`"`)
		requireAll(t, ".reviewdog.yml", readProjectFile(t, project, ".reviewdog.yml"),
			"  govulncheck:\n", "    cmd: govulncheck ./...", `"%.%#: %f:%l:%c: %m"`)
		requireNoFile(t, project, ".anti-slop/govulncheck.sh")
	})
	t.Run("a reachable vulnerable dependency is reported", func(t *testing.T) {
		project, base := vulnProject(t, local)
		initRoles(t, bin, project)
		requireDependency(t, world, project, "v1.0.0")
		run := lintGovulncheck(t, world, project, base)
		// Reviewdog reports the trace lines the errorformat matches, so the finding is the
		// call that reaches the vulnerable function, not the advisory's own text.
		requireAll(t, "the lint task's findings", run.stdout, "main.go:5:", "calls vuln.Parse")
		if run.code != 0 {
			t.Errorf("the lint task exited %d for a finding, want 0\n%s%s", run.code, run.stdout, run.stderr)
		}
	})
	t.Run("a fixed dependency is clean", func(t *testing.T) {
		project, base := vulnProject(t, local)
		initRoles(t, bin, project)
		requireDependency(t, world, project, "v1.0.1")
		run := lintGovulncheck(t, world, project, base)
		if run.code != 0 || strings.Contains(run.stdout, vulnAdvisory) || strings.Contains(run.stdout, "main.go:5:") {
			t.Errorf("the control exited %d and reported:\n%s%s", run.code, run.stdout, run.stderr)
		}
	})
	t.Run("a toolchain that cannot be had stops the scan", func(t *testing.T) {
		project, base := vulnProject(t, local)
		initRoles(t, bin, project)
		requireDependency(t, world, project, "v1.0.0")
		gomod := strings.Replace(readProjectFile(t, project, "go.mod"), "toolchain "+local, "toolchain go1.99.99", 1)
		writeProjectFile(t, project, "go.mod", gomod)
		gitIn(t, project, "commit", "-q", "-a", "-m", "toolchain")
		run := lintGovulncheck(t, world, project, base)
		if run.code == 0 || strings.Contains(run.stdout, vulnAdvisory) {
			t.Errorf("the scan exited %d and reported:\n%s%s", run.code, run.stdout, run.stderr)
		}
		// Reviewdog keeps the command's own output to itself and reports only that the runner
		// failed with no findings, so the cause is read from the runner's command line.
		direct := runnerCommand(t, withDatabase(t, world, project), "govulncheck")
		cause := exec.CommandContext(t.Context(), "sh", "-c", direct)
		cause.Dir = project
		cause.Env = append(os.Environ(), world.env...)
		out, _ := cause.CombinedOutput()
		requireAll(t, "the runner's log", string(out), "go1.99.99")
	})
	t.Run("a project without a go.mod gets none of it", func(t *testing.T) {
		project := t.TempDir()
		writeProjectFile(t, project, "main.go", vulnBase)
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || result.Roles.Vulncheck {
			t.Fatalf("init exited %d with roles %+v, want 0 and no vulnerability check", code, result.Roles)
		}
		for _, name := range []string{".reviewdog.yml", "mise.toml", "mise.lock"} {
			if got := readProjectFile(t, project, name); strings.Contains(got, "govulncheck") {
				t.Errorf("%s names the vulnerability check of a project without a go.mod:\n%s", name, got)
			}
		}
	})
}
