package features

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	floorModule = "example.invalid/floors"
	// floorTool is the version init pins, the one the generated check runs.
	floorTool = "2.23.0"
	// floorToolSum is the SHA-256 of its linux amd64 archive.
	floorToolSum = "5a19fb5858e73888e287bf09930b72f91c44f846826665fc06f17a6bd7cac948"
)

// deeper is the end of the pattern of a "/**" glob: the packages below, but no file.
const deeper = `(/([^/]+/)*([^/]*[^/o]|[^/]*[^/g]o|[^/]*[^/.]go|o|go))?$`

var floorRoleFlags = []string{
	"--roles", "domain=internal/domain/**",
	"--roles", "adapters=internal/adapters/**",
	"--roles", "cmd=app",
}

// straight is a package-level counter and the n statements that bump it: one
// block, so a test runs all of them or none.
func straight(n int) string {
	return strings.Repeat("\tsink++\n", n)
}

// sized is a package whose Covered function holds covered statements and whose
// Uncovered function holds the rest, and the test that runs only Covered.
func sized(name string, covered, uncovered int) map[string]string {
	dir := "internal/domain/" + name + "/"
	source := "package " + name + "\n\nvar sink int\n\nfunc Covered() {\n" + straight(covered) + "}\n"
	if uncovered > 0 {
		source += "\nfunc Uncovered() {\n" + straight(uncovered) + "}\n"
	}
	return map[string]string{
		dir + name + ".go":      source,
		dir + name + "_test.go": "package " + name + "\n\nimport \"testing\"\n\nfunc TestCovered(t *testing.T) { Covered() }\n",
	}
}

// floorFixture is a module of five domain packages and two more roles. The
// covered package is big and whole, so pooled with the rest it would carry the
// domain over 80%, and the rest are each held alone:
//   - hidden runs one of two statements, 50%, and is the one under its floor;
//   - edge runs 1599 of 1999, 79.99%, which the tool rounds to 80.0%;
//   - under runs 799 of 1000, 79.9%, a tenth under;
//   - types declares and holds no statement.
//
// The store adapter and the program are reached by the scenario only: the unit
// tests run one of the store's four functions and the program has no test.
func floorFixture() map[string]string {
	files := map[string]string{
		"go.mod": "module " + floorModule + "\n\ngo 1.27\n",
		"app/main.go": "package main\n\nimport \"" + floorModule + "/internal/adapters/store\"\n\n" +
			"func main() {\n\tstore.Save()\n\tstore.Load()\n\tstore.Close()\n}\n",
		"internal/adapters/store/store.go": "package store\n\nfunc Open() int { return 1 }\n\n" +
			"func Save() int { return 2 }\n\nfunc Load() int { return 3 }\n\nfunc Close() int { return 4 }\n",
		"internal/adapters/store/store_test.go": "package store\n\nimport \"testing\"\n\nfunc TestOpen(t *testing.T) { Open() }\n",
		"internal/domain/types/types.go":        "package types\n\ntype Order struct{ ID int }\n",
	}
	for name, spec := range map[string][2]int{"covered": {100, 0}, "hidden": {1, 1}, "edge": {1599, 400}, "under": {799, 201}} {
		for file, content := range sized(name, spec[0], spec[1]) {
			files[file] = content
		}
	}
	return files
}

// scenario runs the program the check built with coverage, as a scenario would.
var scenario = []string{"sh", "-c", `"$SCENARIO_BIN_DIR/app"`}

var builtCoverageTool struct {
	once sync.Once
	root string
	bin  string
	err  error
}

// coverageToolDir is the folder of a go-test-coverage to put on the PATH: the
// one the PATH has, which mise install --locked puts there, and else the pinned
// version built from the Go module cache or the module proxy.
func coverageToolDir(t *testing.T) string {
	t.Helper()
	if found, err := exec.LookPath("go-test-coverage"); err == nil {
		return filepath.Dir(found)
	}
	builtCoverageTool.once.Do(func() {
		builtCoverageTool.root, builtCoverageTool.bin, builtCoverageTool.err = buildCoverageTool(t.Context())
	})
	if builtCoverageTool.err != nil {
		t.Skipf("go-test-coverage %s is not on the PATH and cannot be built: %v", floorTool, builtCoverageTool.err)
	}
	return builtCoverageTool.bin
}

// buildCoverageTool builds the pinned go-test-coverage in a module of its own, so
// the project under test and this module's go.mod are left alone. With the module
// proxy off, as in a sandbox, it reads the module cache and trusts it. It returns
// the folder it made and, in it, the one holding the tool.
func buildCoverageTool(ctx context.Context) (string, string, error) {
	dir, err := os.MkdirTemp("", "anti-slop-coverage-tool-")
	if err != nil {
		return "", "", err
	}
	module := "module tool\n\ngo 1.27\n\nrequire github.com/vladopajic/go-test-coverage/v2 v" + floorTool + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(module), 0o600); err != nil {
		return dir, "", err
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(dir, "bin", "go-test-coverage"),
		"github.com/vladopajic/go-test-coverage/v2")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	if proxy, err := exec.CommandContext(ctx, "go", "env", "GOPROXY").Output(); err == nil && strings.TrimSpace(string(proxy)) == "off" {
		cmd.Env = append(cmd.Env, "GOSUMDB=off")
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return dir, "", fmt.Errorf("%w\n%s", err, out)
	}
	return dir, filepath.Join(dir, "bin"), nil
}

func floorProject(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("the generated check is a POSIX shell script")
	}
	project := t.TempDir()
	for name, content := range files {
		writeProjectFile(t, project, name, content)
	}
	return project
}

// floorRun runs the generated check in the project with the pinned tool on the
// PATH, and gives what it printed together.
func floorRun(t *testing.T, project string, command ...string) (string, int) {
	t.Helper()
	args := append([]string{".anti-slop/coverage.sh"}, command...)
	cmd := exec.CommandContext(t.Context(), "sh", args...)
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "PATH="+coverageToolDir(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	exit, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("the check did not run: %v\n%s", err, out)
	}
	return string(out), exit.ExitCode()
}

// below is the packages the tool names under their floor, each with its figure.
func below(output string) map[string]string {
	found := map[string]string{}
	listed := false
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case strings.HasPrefix(line, "below threshold:"):
			listed = true
		case line == "":
			listed = false
		case listed:
			fields := strings.Fields(line)
			found[fields[0]] = strings.Join(fields[1:], " ")
		}
	}
	return found
}

// statementsOf is the statements of the package directory dir that the profile
// holds, and how many of them it ran at least once.
func statementsOf(t *testing.T, profile, dir string) (int, int) {
	t.Helper()
	data, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	total, covered := 0, 0
	for line := range strings.Lines(string(data)) {
		file, rest, found := strings.Cut(line, ":")
		if !found || filepath.ToSlash(filepath.Dir(file)) != floorModule+"/"+dir {
			continue
		}
		fields := strings.Fields(rest)
		statements, _ := strconv.Atoi(fields[1])
		count, _ := strconv.Atoi(fields[2])
		total += statements
		if count > 0 {
			covered += statements
		}
	}
	return covered, total
}

func floorsHoldEachPackageAlone(t *testing.T, bin string) {
	project := floorProject(t, floorFixture())
	result, code := initRoles(t, bin, project, floorRoleFlags...)
	if code != 0 || result.Roles == nil || !result.Roles.Floors {
		t.Fatalf("init exited %d with roles %+v, want 0 and coverage floors", code, result.Roles)
	}
	out, code := floorRun(t, project, scenario...)
	if code == 0 {
		t.Fatalf("the check passed with packages under their floors:\n%s", out)
	}
	got := below(out)
	if len(got) != 2 || !strings.HasPrefix(got["internal/domain/hidden"], "50.0% (1/2)") ||
		!strings.HasPrefix(got["internal/domain/under"], "79.9% (799/1000)") {
		t.Errorf("the check named %v, want hidden at 50.0%% and under at 79.9%%:\n%s", got, out)
	}
	for _, held := range []string{"internal/domain/covered", "internal/domain/edge", "internal/domain/types", "app", "internal/adapters/store"} {
		if _, named := got[held]; named {
			t.Errorf("the check named %s, which meets its floor:\n%s", held, out)
		}
	}
	covered, total := statementsOf(t, filepath.Join(project, ".anti-slop/coverage/merged.out"), "internal/domain/edge")
	if covered != 1599 || total != 1999 || covered*100 >= 80*total {
		t.Errorf("the boundary package ran %d of %d, want 1599 of 1999, a hair under 80%%", covered, total)
	}
	if _, empty := statementsOf(t, filepath.Join(project, ".anti-slop/coverage/unit.out"), "internal/domain/types"); empty != 0 {
		t.Errorf("the package with no statements has %d in the profile", empty)
	}
}

// TestInitGoCoverageFloors runs init over fixture modules and then the check it
// generated, through the public commands only: anti-slop init, and the script
// beside the pinned go-test-coverage, with go test, go build -cover and go tool
// covdata under it.
func TestInitGoCoverageFloors(t *testing.T) {
	bin := rolesBinary(t)
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, bin string)
	}{
		{"a covered package does not hide one under its floor", floorsHoldEachPackageAlone},
		{"lines only a scenario reaches count in the merged result", floorsCountScenarios},
		{"every package at its floor passes", floorsPassWhenEveryPackageMeetsThem},
		{"roles without statements pass with a message", floorsOfAProjectWithNoDomainStatements},
		{"floors only report until roles are declared", floorsOnlyReportUntilRolesAreDeclared},
		{"the project's own configuration is merged", floorsMergeWithTheProjectsConfiguration},
		{"a configuration that cannot be merged is refused", floorsRefuseAConfigurationTheyCannotMerge},
		{"a project without a go.mod gets none of it", floorsAreGoModuleOnly},
		{"the tool is pinned with its checksum", floorsPinTheToolAndName},
		{"a floor holds a package, not its files", floorsHoldPackagesNotFiles},
	} {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, bin) })
	}
}

func floorsCountScenarios(t *testing.T, bin string) {
	project := floorProject(t, floorFixture())
	if _, code := initRoles(t, bin, project, floorRoleFlags...); code != 0 {
		t.Fatalf("init exited %d", code)
	}
	out, _ := floorRun(t, project, scenario...)
	for _, held := range []string{"app", "internal/adapters/store"} {
		if _, named := below(out)[held]; named {
			t.Errorf("%s was under its floor with the scenario run:\n%s", held, out)
		}
	}
	unit := filepath.Join(project, ".anti-slop/coverage/unit.out")
	merged := filepath.Join(project, ".anti-slop/coverage/merged.out")
	for _, want := range []struct {
		dir            string
		unit, combined int
		total          int
	}{{"internal/adapters/store", 1, 4, 4}, {"app", 0, 3, 3}} {
		if covered, total := statementsOf(t, unit, want.dir); covered != want.unit || total != want.total {
			t.Errorf("the unit tests ran %d of %d statements of %s, want %d of %d", covered, total, want.dir, want.unit, want.total)
		}
		if covered, total := statementsOf(t, merged, want.dir); covered != want.combined || total != want.total {
			t.Errorf("the merged result has %d of %d statements of %s, want %d of %d", covered, total, want.dir, want.combined, want.total)
		}
	}
	alone, code := floorRun(t, project)
	got := below(alone)
	if code == 0 || !strings.HasPrefix(got["internal/adapters/store"], "25.0% (1/4)") || !strings.HasPrefix(got["app"], "0.0% (0/3)") {
		t.Errorf("without the scenario the check exited %d naming %v, want store at 25.0%% and app at 0.0%%:\n%s", code, got, alone)
	}
	if !strings.Contains(alone, "no scenario command was given, so only the unit tests count") {
		t.Errorf("the check did not say it ran no scenario:\n%s", alone)
	}
}

func floorsPassWhenEveryPackageMeetsThem(t *testing.T, bin string) {
	files := floorFixture()
	files["internal/domain/hidden/rest_test.go"] = "package hidden\n\nimport \"testing\"\n\nfunc TestUncovered(t *testing.T) { Uncovered() }\n"
	files["internal/domain/under/rest_test.go"] = "package under\n\nimport \"testing\"\n\nfunc TestUncovered(t *testing.T) { Uncovered() }\n"
	project := floorProject(t, files)
	initRoles(t, bin, project, floorRoleFlags...)
	out, code := floorRun(t, project, scenario...)
	if code != 0 || len(below(out)) != 0 || !strings.Contains(out, "PASS") {
		t.Errorf("the check exited %d naming %v, want a pass:\n%s", code, below(out), out)
	}
}

func floorsOfAProjectWithNoDomainStatements(t *testing.T, bin string) {
	project := floorProject(t, map[string]string{
		"go.mod":                         "module " + floorModule + "\n\ngo 1.27\n",
		"internal/domain/types/types.go": "package types\n\ntype Order struct{ ID int }\n",
	})
	initRoles(t, bin, project, floorRoleFlags...)
	out, code := floorRun(t, project)
	if code != 0 || !strings.Contains(out, "no package of a declared role has statements, so there is no floor to hold") {
		t.Errorf("the check exited %d, want a pass that says there is no floor to hold:\n%s", code, out)
	}
}

func floorsOnlyReportUntilRolesAreDeclared(t *testing.T, bin string) {
	project := floorProject(t, floorFixture())
	result, code := initRoles(t, bin, project)
	if code != 0 || result.Roles == nil || result.Roles.Floors {
		t.Fatalf("init exited %d with roles %+v, want 0 and no floors", code, result.Roles)
	}
	requireNoFile(t, project, ".anti-slop/coverage-floors.txt")
	config := readProjectFile(t, project, ".testcoverage.yml")
	requireAll(t, ".testcoverage.yml", config, "package: 0\n", "profile: .anti-slop/coverage/unit.out,.anti-slop/coverage/merged.out\n")
	if strings.Contains(config, "\noverride:") {
		t.Errorf("the undeclared project's configuration has overrides:\n%s", config)
	}
	out, code := floorRun(t, project, scenario...)
	requireAll(t, "the report", out, "no roles are declared in anti-slop.yaml, so the floors only report", "Total test coverage:")
	if code != 0 {
		t.Errorf("the check exited %d without a declared role:\n%s", code, out)
	}
}

const ownCoverageConfig = `# Mine, and init must leave it alone.
threshold:
  file: 10
  package: 50
exclude:
  paths:
    - \.pb\.go$
override:
  - path: ^internal/domain/hidden$
    threshold: 40
`

func floorsMergeWithTheProjectsConfiguration(t *testing.T, bin string) {
	project := floorProject(t, floorFixture())
	writeProjectFile(t, project, ".testcoverage.yml", ownCoverageConfig)
	if _, code := initRoles(t, bin, project, floorRoleFlags...); code != 0 {
		t.Fatalf("init exited %d", code)
	}
	config := readProjectFile(t, project, ".testcoverage.yml")
	requireAll(t, ".testcoverage.yml", config, "# Mine, and init must leave it alone.", "file: 10", "package: 50",
		`\.pb\.go$`, "path: ^internal/domain/hidden$", "threshold: 40", "# anti-slop init: role-domain", "threshold: 80")
	if first, second := strings.Index(config, "hidden$"), strings.Index(config, "role-domain"); first > second {
		t.Errorf("the project's own override comes after init's:\n%s", config)
	}
	if _, code := initRoles(t, bin, project, floorRoleFlags...); code != 0 || readProjectFile(t, project, ".testcoverage.yml") != config {
		t.Errorf("a second init exited %d or changed the merged configuration:\n%s", code, readProjectFile(t, project, ".testcoverage.yml"))
	}
	if _, code := initRoles(t, bin, project, "--roles", "domain=internal/domain/covered"); code != 0 {
		t.Fatalf("third init exited %d", code)
	}
	changed := readProjectFile(t, project, ".testcoverage.yml")
	requireAll(t, ".testcoverage.yml", changed, "# Mine, and init must leave it alone.", "path: ^internal/domain/hidden$", "^internal/domain/covered$")
	if strings.Contains(changed, "internal/domain/(.+/)?") || strings.Contains(changed, "internal/domain(/") {
		t.Errorf("the replaced role kept its old floor:\n%s", changed)
	}
	out, _ := floorRun(t, project, scenario...)
	if _, named := below(out)["internal/domain/hidden"]; named {
		t.Errorf("the project's own override did not come first:\n%s", out)
	}
}

func floorsRefuseAConfigurationTheyCannotMerge(t *testing.T, bin string) {
	for name, content := range map[string]string{"a list": "- a\n", "not YAML": "threshold: [1\n"} {
		project := floorProject(t, floorFixture())
		writeProjectFile(t, project, ".testcoverage.yml", content)
		result, code := initRoles(t, bin, project, floorRoleFlags...)
		if code != 82 || len(result.Problems) != 1 || result.Problems[0].Rule != "init.configuration" {
			t.Errorf("%s: init exited %d with %+v, want 82 and one init.configuration problem", name, code, result.Problems)
		}
		if got := readProjectFile(t, project, ".testcoverage.yml"); got != content {
			t.Errorf("%s: init changed a configuration it refused:\n%s", name, got)
		}
		requireNoFile(t, project, "mise.toml")
	}
}

func floorsAreGoModuleOnly(t *testing.T, bin string) {
	project := floorProject(t, map[string]string{"main.go": "package main\n\nfunc main() {}\n", "internal/domain/d.go": "package domain\n"})
	result, code := initRoles(t, bin, project, "--roles", "domain=internal/domain")
	if code != 0 || result.Roles == nil || result.Roles.Floors {
		t.Fatalf("init exited %d with roles %+v, want 0 and no floors", code, result.Roles)
	}
	for _, name := range []string{".testcoverage.yml", ".anti-slop/coverage.sh", ".anti-slop/coverage-floors.txt"} {
		requireNoFile(t, project, name)
	}
	for _, name := range []string{"mise.toml", "mise.lock"} {
		if got := readProjectFile(t, project, name); strings.Contains(got, "go-test-coverage") || strings.Contains(got, "coverage") {
			t.Errorf("%s names coverage in a project without a go.mod:\n%s", name, got)
		}
	}
}

func floorsPinTheToolAndName(t *testing.T, bin string) {
	project := floorProject(t, floorFixture())
	initRoles(t, bin, project, floorRoleFlags...)
	requireAll(t, "mise.toml", readProjectFile(t, project, "mise.toml"),
		`"github:vladopajic/go-test-coverage" = "`+floorTool+`"`, "[tasks.coverage]", `run = "sh .anti-slop/coverage.sh"`)
	requireAll(t, "mise.lock", readProjectFile(t, project, "mise.lock"), "sha256:"+floorToolSum,
		"https://github.com/vladopajic/go-test-coverage/releases/download/v"+floorTool+"/go-test-coverage_v"+floorTool+"_linux_amd64.tar.gz")
	floors := readProjectFile(t, project, ".anti-slop/coverage-floors.txt")
	want := "^internal/domain" + deeper + "\n^internal/adapters" + deeper + "\n^app$\n"
	if !strings.HasSuffix(floors, "\n"+want) {
		t.Errorf("the floors file lists\n%s\nwant it to end with\n%s", floors, want)
	}
	text := runInit(t, bin, project)
	if !strings.Contains(text.stdout, "Coverage floors: .testcoverage.yml holds each package of a declared role to its own floor of 80%") {
		t.Errorf("init printed\n%s", text.stdout)
	}
}

// A floor holds a package, never a file in it: the tool matches an override
// against each file's path too, so a pattern naming a file would fail a package
// that meets its floor for one thin file, and "*" would hold the files of the
// root, which are no package of that role.
func floorsHoldPackagesNotFiles(t *testing.T, bin string) {
	files := sized("mixed", 20, 0)
	files["internal/domain/mixed/thin.go"] = "package mixed\n\nfunc Thin() {\n\tsink++\n}\n"
	files["go.mod"] = "module " + floorModule + "\n\ngo 1.27\n"
	files["main.go"] = "package main\n\nfunc main() {\n\tprintln(1)\n}\n"
	project := floorProject(t, files)
	if _, code := initRoles(t, bin, project, "--roles", "domain=internal/domain/**", "--roles", "cmd=*"); code != 0 {
		t.Fatalf("init exited %d", code)
	}
	out, code := floorRun(t, project)
	if got := below(out); code != 0 || len(got) != 0 {
		t.Errorf("the check exited %d naming %v, want a pass: a package at 20 of 21 statements meets its floor, and the root's file is held by no role:\n%s", code, got, out)
	}
	covered, total := statementsOf(t, filepath.Join(project, ".anti-slop/coverage/unit.out"), "internal/domain/mixed")
	if covered != 20 || total != 21 {
		t.Errorf("the package ran %d of %d statements, want 20 of 21", covered, total)
	}
}
