package features

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// itosCCVersion is the itos-cc init pins, which has the coverage floors command.
const itosCCVersion = "0.60.0"

var builtItosCC struct {
	once sync.Once
	dir  string
	err  error
}

// itosCCDir is the folder of the itos-cc to put on the PATH: the one the PATH has when it
// holds the floors command, which mise install --locked puts there, and else the release
// the generated mise.lock pins, fetched and checked against that lock's checksum.
func itosCCDir(t *testing.T, lock string) string {
	t.Helper()
	if found, err := exec.LookPath("itos-cc"); err == nil {
		if exec.CommandContext(t.Context(), found, "coverage", "floors", "--help").Run() == nil {
			return filepath.Dir(found)
		}
	}
	builtItosCC.once.Do(func() { builtItosCC.dir, builtItosCC.err = fetchItosCC(t.Context(), lock) })
	if builtItosCC.err != nil {
		t.Skipf("itos-cc %s is not on the PATH and cannot be fetched: %v", itosCCVersion, builtItosCC.err)
	}
	return builtItosCC.dir
}

// lockedRelease is the checksum and the URL the lock gives itos-cc for this platform.
func lockedRelease(lock string) (sum, url string, err error) {
	platform := map[string]string{"linux/amd64": "linux-x64", "linux/arm64": "linux-arm64", "darwin/amd64": "macos-x64",
		"darwin/arm64": "macos-arm64", "windows/amd64": "windows-x64"}[runtime.GOOS+"/"+runtime.GOARCH]
	header := `[tools."github:donvargax/itos-cc"."platforms.` + platform + `"]`
	_, table, found := strings.Cut(lock, header+"\n")
	if !found {
		return "", "", fmt.Errorf("mise.lock pins no itos-cc for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	for line := range strings.Lines(table) {
		if strings.HasPrefix(line, "[") {
			break
		}
		if value, ok := strings.CutPrefix(line, "checksum = "); ok {
			sum = strings.Trim(strings.TrimSpace(value), `"`)
		}
		if value, ok := strings.CutPrefix(line, "url = "); ok {
			url = strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	return strings.TrimPrefix(sum, "sha256:"), url, nil
}

func fetchItosCC(ctx context.Context, lock string) (string, error) {
	sum, url, err := lockedRelease(lock)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, response.Status)
	}
	archive, err := io.ReadAll(io.LimitReader(response.Body, 256<<20))
	if err != nil {
		return "", err
	}
	if got := sha256.Sum256(archive); hex.EncodeToString(got[:]) != sum {
		return "", fmt.Errorf("%s does not match the checksum in mise.lock", url)
	}
	dir, err := os.MkdirTemp("", "anti-slop-itos-cc-")
	if err != nil {
		return "", err
	}
	name := "itos-cc"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary, err := extractMember(archive, name)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, name), binary, 0o700)
	}
	if err != nil {
		return dir, errors.Join(err, os.RemoveAll(dir))
	}
	return dir, nil
}

// extractMember is the file called name in a .tar.gz or .zip archive.
func extractMember(archive []byte, name string) ([]byte, error) {
	if reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive))); err == nil {
		for _, file := range reader.File {
			if file.Name != name {
				continue
			}
			member, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer func() { _ = member.Close() }()
			return io.ReadAll(io.LimitReader(member, 256<<20))
		}
		return nil, errors.New("the archive holds no " + name)
	}
	zipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	files := tar.NewReader(zipped)
	for {
		header, err := files.Next()
		if err != nil {
			return nil, errors.New("the archive holds no " + name)
		}
		if header.Name == name {
			return io.ReadAll(io.LimitReader(files, 256<<20))
		}
	}
}

// floorsTask runs the generated coverage task in project with itos-cc on the PATH, and
// gives what it printed together and its exit code.
func floorsTask(t *testing.T, project, toolDir string) (string, int) {
	t.Helper()
	t.Setenv("PATH", toolDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return runTask(t, project, "coverage")
}

// statementsFixture is a module with one package of 2500 statements, whose test runs the
// first covered of them.
func statementsFixture(covered int, extra map[string]string) map[string]string {
	body := func(name string, count int) string {
		return "func " + name + "() {\n" + strings.Repeat("\tsink++\n", count) + "}\n"
	}
	files := map[string]string{
		"go.mod": "module " + coverageModule + "\n\ngo 1.27\n",
		"big/b.go": "package big\n\nvar sink int\n\n" + body("Covered", covered) + "\n" +
			body("Uncovered", 2500-covered),
		"big/b_test.go": "package big\n\nimport \"testing\"\n\nfunc TestCovered(t *testing.T) { Covered() }\n",
	}
	for name, content := range extra {
		files[name] = content
	}
	return files
}

// declaredRoles are the roles the floor fixtures declare: poor and well, one package each.
var declaredRoles = []string{"--roles", "domain=poor", "--roles", "adapters=well"}

// TestInitGoCoverageFloors runs init over Go modules and the generated coverage task through
// the pinned itos-cc: a package under its floor fails the task by name whatever the other
// packages cover, the scenario command's coverage counts toward the floor, and a project's
// own settings and a second init leave the generated configuration as it was.
func TestInitGoCoverageFloors(t *testing.T) {
	bin := rolesBinary(t)
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, bin string)
	}{
		{"the pin, the lock, the one-line task and the floors of the declared globs", checkFloorsConfiguration},
		{"a package under its floor fails the task by name, however well another is covered", checkUnderFloorFails},
		{"the scenario command's coverage merges with the unit tests' and passes", checkScenarioMerges},
		{"a package without a statement, a rounded figure and globs that match nothing follow itos-cc", checkUpstreamEdges},
		{"a project with no declared roles reports the coverage and passes", checkNoFloorsPasses},
		{"a second init keeps the generated configuration and the project's own", checkSecondInit},
		{"a project without a go.mod gets no coverage task and no itos-cc pin", checkNoModuleNoTask},
	} {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, bin) })
	}
}

// initFloors writes the fixture and runs init over it with args, and returns the project.

func initFloors(t *testing.T, bin string, files map[string]string, args ...string) string {
	t.Helper()
	project := writeFixture(t, files)
	if _, code := initRoles(t, bin, project, args...); code != 0 {
		t.Fatalf("init exited %d", code)
	}
	return project
}

func checkFloorsConfiguration(t *testing.T, bin string) {
	project := initFloors(t, bin, coverageFixture(nil), declaredRoles...)
	manifest := readProjectFile(t, project, "mise.toml")
	requireAll(t, "mise.toml", manifest, `"github:donvargax/itos-cc" = "`+itosCCVersion+`"`)
	requireAll(t, "mise.lock", readProjectFile(t, project, "mise.lock"),
		`[[tools."github:donvargax/itos-cc"]]`, `version = "`+itosCCVersion+`"`,
		`[tools."github:donvargax/itos-cc"."platforms.linux-x64"]`,
		`checksum = "sha256:eb0567402fa7697075e26ba8c7fadeda300a3b2921ba2196df38855830e535c5"`,
		`url = "https://github.com/donvargax/itos-cc/releases/download/v`+itosCCVersion+`/itos-cc-`+itosCCVersion+`-linux-amd64.tar.gz"`)
	if got := taskRuns(t, manifest)["coverage"]; got != `"itos-cc coverage floors"` {
		t.Errorf("the coverage task runs %s, want the one line %q", got, "itos-cc coverage floors")
	}
	for _, name := range []string{".anti-slop/coverage.sh", ".testcoverage.yml", ".anti-slop/coverage-floors.txt"} {
		requireNoFile(t, project, name)
	}
	floors := readProjectFile(t, project, "itos-cc.yaml")
	requireAll(t, "itos-cc.yaml", floors, "coverage:", "  floors:", `        - "poor"`, `        - "well"`, "      floor: 80")
	if strings.Contains(floors, "scenario_command") {
		t.Errorf("itos-cc.yaml sets a scenario command the project did not:\n%s", floors)
	}
}

func checkUnderFloorFails(t *testing.T, bin string) {
	project := initFloors(t, bin, coverageFixture(nil), declaredRoles...)
	out, code := floorsTask(t, project, itosCCDir(t, readProjectFile(t, project, "mise.lock")))
	if code != 1 {
		t.Fatalf("the coverage task exited %d, want 1:\n%s", code, out)
	}
	requireAll(t, "the report", out, "poor: 20.0%", "floor 80.0%", "poor is at 20.0%, below its floor of 80.0%", "well: 100.0%")
	if strings.Contains(out, "well is at") {
		t.Errorf("the report names the well-covered package as below its floor:\n%s", out)
	}
}

func checkScenarioMerges(t *testing.T, bin string) {
	project := initFloors(t, bin, coverageFixture(map[string]string{
		"cmd/tool/main.go": "package main\n\nimport \"" + coverageModule + "/poor\"\n\nfunc main() { poor.Uncovered() }\n",
		"itos-cc.yaml":     "# The project's own settings.\ncoverage:\n  scenario_command: tool\n",
	}), declaredRoles...)
	config := readProjectFile(t, project, "itos-cc.yaml")
	requireAll(t, "itos-cc.yaml", config, "# The project's own settings.", "  scenario_command: tool", `- "poor"`, "floor: 80")
	out, code := floorsTask(t, project, itosCCDir(t, readProjectFile(t, project, "mise.lock")))
	if code != 0 {
		t.Fatalf("the coverage task exited %d with the scenario covering the rest:\n%s", code, out)
	}
	requireAll(t, "the report", out, "poor: 100.0%", "well: 100.0%", "all 2 packages under a floor meet it")
}

func checkUpstreamEdges(t *testing.T, bin string) {
	project := initFloors(t, bin, statementsFixture(1999, map[string]string{"empty/e.go": "package empty\n\ntype T struct{}\n"}),
		"--roles", "domain=big", "--roles", "adapters=empty")
	out, code := floorsTask(t, project, itosCCDir(t, readProjectFile(t, project, "mise.lock")))
	if code != 0 {
		t.Fatalf("the coverage task exited %d for 79.96%% under a floor of 80:\n%s", code, out)
	}
	requireAll(t, "the report", out, "big: 80.0%", "1999 of 2500 statements", "floor 80.0%", "all 1 package under a floor meet it")
	if strings.Contains(out, "empty:") {
		t.Errorf("the report lists a package without a statement:\n%s", out)
	}
	none := initFloors(t, bin, coverageFixture(nil), "--roles", "domain=nowhere/**")
	out, code = floorsTask(t, none, itosCCDir(t, readProjectFile(t, none, "mise.lock")))
	if code != 0 {
		t.Fatalf("the coverage task exited %d with globs that match no package:\n%s", code, out)
	}
	requireAll(t, "the report", out, "poor: 20.0%", "no floor", "no package is under a floor")
}

func checkNoFloorsPasses(t *testing.T, bin string) {
	project := initFloors(t, bin, coverageFixture(nil))
	requireNoFile(t, project, "itos-cc.yaml")
	out, code := floorsTask(t, project, itosCCDir(t, readProjectFile(t, project, "mise.lock")))
	if code != 0 {
		t.Fatalf("the coverage task exited %d with no floor declared:\n%s", code, out)
	}
	requireAll(t, "the report", out, "poor: 20.0%", "well: 100.0%")
}

func checkSecondInit(t *testing.T, bin string) {
	project := initFloors(t, bin, coverageFixture(map[string]string{
		"itos-cc.yaml": "coverage:\n  default_floor: 10\n  floors:\n    - paths: [\"well\"]\n      floor: 95\n",
	}), declaredRoles...)
	first := readProjectFile(t, project, "itos-cc.yaml")
	requireAll(t, "itos-cc.yaml", first, "default_floor: 10", "floor: 95", `- "poor"`, "# anti-slop init:")
	if strings.Index(first, "floor: 95") > strings.Index(first, `- "poor"`) {
		t.Errorf("init's floors come before the project's own rule:\n%s", first)
	}
	if _, code := initRoles(t, bin, project); code != 0 {
		t.Fatalf("the second init exited %d", code)
	}
	if second := readProjectFile(t, project, "itos-cc.yaml"); second != first {
		t.Errorf("a second init changed itos-cc.yaml:\n%s\nbecame\n%s", first, second)
	}
	fresh := initFloors(t, bin, coverageFixture(nil), declaredRoles...)
	before := readProjectFile(t, fresh, "itos-cc.yaml")
	initRoles(t, bin, fresh)
	if after := readProjectFile(t, fresh, "itos-cc.yaml"); after != before {
		t.Errorf("a second init changed the generated itos-cc.yaml:\n%s\nbecame\n%s", before, after)
	}
}

func checkNoModuleNoTask(t *testing.T, bin string) {
	project := initFloors(t, bin, map[string]string{"main.go": vulnBase})
	for _, name := range []string{"mise.toml", "mise.lock"} {
		if got := readProjectFile(t, project, name); strings.Contains(got, "itos-cc") || strings.Contains(got, "coverage") {
			t.Errorf("%s names itos-cc or coverage in a project without a go.mod:\n%s", name, got)
		}
	}
	requireNoFile(t, project, "itos-cc.yaml")
}

// TestInitGoCoverageFloorsMerge runs init over itos-cc.yaml files a project already has: init's
// entry follows the declared roles, the project's own settings stay, and a file init cannot
// merge into is refused.
func TestInitGoCoverageFloorsMerge(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("a change of roles replaces init's entry and keeps the project's keys", func(t *testing.T) {
		project := initFloors(t, bin, coverageFixture(map[string]string{
			"itos-cc.yaml": "coverage:\n  scenario_command: tool\n  floors:\n    - paths: [\"poor\"]\n      floor: 10\n",
		}), declaredRoles...)
		if _, code := initRoles(t, bin, project, "--roles", "domain=well"); code != 0 {
			t.Fatalf("init exited %d", code)
		}
		got := readProjectFile(t, project, "itos-cc.yaml")
		requireAll(t, "itos-cc.yaml", got, "scenario_command: tool", `paths: ["poor"]`, "floor: 10", `- "well"`)
		if strings.Contains(got, `- "poor"`) {
			t.Errorf("init kept a glob of a role it no longer declares:\n%s", got)
		}
	})
	t.Run("no declared role drops init's entry and the keys it leaves empty", func(t *testing.T) {
		project := initFloors(t, bin, coverageFixture(nil), declaredRoles...)
		writeProjectFile(t, project, "anti-slop.yaml", "version: 1\ngo:\n  roles: []\n  slices: []\n")
		if _, code := initRoles(t, bin, project); code != 0 {
			t.Fatalf("init exited %d", code)
		}
		if got := strings.TrimSpace(readProjectFile(t, project, "itos-cc.yaml")); got != "{}" {
			t.Errorf("itos-cc.yaml is %q after the roles went, want {}", got)
		}
	})
	t.Run("a file init cannot merge into is refused and left as it is", func(t *testing.T) {
		for _, existing := range []string{"coverage: [a]\n", "coverage:\n  floors: all\n", "coverage: [\n", "- a\n"} {
			project := writeFixture(t, coverageFixture(map[string]string{"itos-cc.yaml": existing}))
			run := runInit(t, bin, project, declaredRoles...)
			if run.code == 0 || !strings.Contains(run.stderr, "itos-cc.yaml") {
				t.Errorf("init over %q exited %d with stderr %q, want a refusal naming itos-cc.yaml", existing, run.code, run.stderr)
			}
			if got := readProjectFile(t, project, "itos-cc.yaml"); got != existing {
				t.Errorf("init changed %q to %q", existing, got)
			}
		}
	})
	t.Run("a file that is not a regular file is refused", func(t *testing.T) {
		project := writeFixture(t, coverageFixture(nil))
		if err := os.Mkdir(filepath.Join(project, "itos-cc.yaml"), 0o750); err != nil {
			t.Fatal(err)
		}
		if run := runInit(t, bin, project, declaredRoles...); run.code == 0 || !strings.Contains(run.stderr, "itos-cc.yaml") {
			t.Errorf("init exited %d with stderr %q, want a refusal naming itos-cc.yaml", run.code, run.stderr)
		}
	})
}
