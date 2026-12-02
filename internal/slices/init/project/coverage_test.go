package project

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// group is a floor group written without naming its type, so the tests read the
// same whatever the type is called.
type group struct {
	name     string
	patterns []string
}

const coverageConfig = ".testcoverage.yml"

var shopGroups = []group{
	{"slice-billing", []string{`^internal/billing(/.+)?$`}},
	{"role-cmd", []string{`^app$`, `^cmd/[^/]*$`}},
}

// floorStacks is a Go module's stacks with the floors of groups set by field name.
func floorStacks(t *testing.T, groups ...group) port.Stacks {
	t.Helper()
	stacks := port.Stacks{Go: true}
	field := reflect.ValueOf(&stacks).Elem().FieldByName("Floors")
	if !field.IsValid() {
		t.Fatal("port.Stacks has no Floors field for the coverage floors")
	}
	floors := reflect.New(field.Type().Elem())
	floors.Elem().FieldByName("Percent").SetInt(80)
	list := floors.Elem().FieldByName("Groups")
	for _, g := range groups {
		item := reflect.New(list.Type().Elem()).Elem()
		item.FieldByName("Name").SetString(g.name)
		item.FieldByName("Patterns").Set(reflect.ValueOf(g.patterns))
		list.Set(reflect.Append(list, item))
	}
	field.Set(floors)
	return stacks
}

// configured runs init's Configure over a folder holding existing, as the
// project's .testcoverage.yml when it is not empty, and gives the folder, the
// configuration it holds after .
func configured(t *testing.T, existing string, stacks port.Stacks) (string, string) {
	t.Helper()
	dir := t.TempDir()
	if existing != "" {
		writeFile(t, dir, coverageConfig, existing)
	}
	return dir, reconfigure(t, dir, stacks)
}

func reconfigure(t *testing.T, dir string, stacks port.Stacks) string {
	t.Helper()
	if failure := (Disk{dir: dir}).Configure(t.Context(), stacks); failure != nil {
		t.Fatalf("Configure: %v", failure)
	}
	return readFile(t, dir, coverageConfig)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestConfigureWritesANewFileOfFloors(t *testing.T) {
	_, got := configured(t, "", floorStacks(t, shopGroups...))
	const want = `# Written by anti-slop init. The floors of the roles in anti-slop.yaml are its overrides,
# marked as its own; the rest is yours and init keeps it.
profile: .anti-slop/coverage/unit.out,.anti-slop/coverage/merged.out
threshold:
  package: 0
override:
  - path: ^internal/billing(/.+)?$ # anti-slop init: slice-billing
    threshold: 80
  - path: ^app$ # anti-slop init: role-cmd
    threshold: 80
  - path: ^cmd/[^/]*$ # anti-slop init: role-cmd
    threshold: 80
`
	if got != want {
		t.Errorf("the coverage configuration is\n%s\nwant\n%s", got, want)
	}
}

func TestConfigureHoldsNothingWithoutGroups(t *testing.T) {
	_, got := configured(t, "  \n", floorStacks(t))
	if strings.Contains(got, "\noverride:") || !strings.Contains(got, "package: 0\n") {
		t.Errorf("a file with no role holds\n%s", got)
	}
}

func TestConfigureKeepsWhatTheProjectSet(t *testing.T) {
	const own = `# mine
profile: cover.out
threshold:
  file: 10
  package: 50
  total: 60
exclude:
  paths:
    - \.pb\.go$
override:
  - path: ^internal/billing$
    threshold: 40
`
	dir, got := configured(t, own, floorStacks(t, shopGroups...))
	for _, want := range []string{"# mine", "profile: cover.out\n", "file: 10", "package: 50", "total: 60", `\.pb\.go$`,
		"path: ^internal/billing$", "threshold: 40", "# anti-slop init: slice-billing", "# anti-slop init: role-cmd"} {
		if !strings.Contains(got, want) {
			t.Errorf("the merge lost %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "package: 0") || strings.Contains(got, "unit.out") {
		t.Errorf("the merge replaced a setting the project made:\n%s", got)
	}
	if strings.Index(got, "^internal/billing$") > strings.Index(got, "slice-billing") {
		t.Errorf("the project's own override is not first:\n%s", got)
	}
	if again := reconfigure(t, dir, floorStacks(t, shopGroups...)); again != got {
		t.Errorf("a second init changed the merge:\n%s", again)
	}
}

// A file that already agrees is left as it is, never re-encoded, so its own
// layout and comments are the project's.
func TestConfigureLeavesAnAgreeingFileAlone(t *testing.T) {
	const agrees = "profile: x.out\nthreshold: {package: 5}\noverride:\n- path: ^app$ # anti-slop init: role-cmd\n  threshold: 80\n"
	_, got := configured(t, agrees, floorStacks(t, group{"role-cmd", []string{"^app$"}}))
	if got != agrees {
		t.Errorf("the coverage configuration is %q, want the file as it was", got)
	}
}

func TestConfigureFollowsTheRoles(t *testing.T) {
	dir, first := configured(t, "", floorStacks(t, shopGroups...))
	second := reconfigure(t, dir, floorStacks(t, group{"role-cmd", []string{"^tool$"}}))
	if first == second || strings.Contains(second, "billing") || strings.Contains(second, "^app$") || !strings.Contains(second, "^tool$") {
		t.Errorf("the roles moved but the floors are\n%s", second)
	}
	none := reconfigure(t, dir, floorStacks(t))
	if strings.Contains(none, "\noverride:") || strings.Contains(none, "anti-slop init:") || !strings.Contains(none, "package: 0") {
		t.Errorf("no roles left floors in\n%s", none)
	}
}

func TestConfigureKeepsAnOverrideListItDoesNotOwn(t *testing.T) {
	_, got := configured(t, "override: {path: x}\nthreshold: 5\n", floorStacks(t, shopGroups...))
	if !strings.Contains(got, "override:") || !strings.Contains(got, "threshold: 5") || strings.Contains(got, "anti-slop init:") {
		t.Errorf("a list the tool would refuse was changed:\n%s", got)
	}
}

func TestConfigureKeepsAnItemWithNoPath(t *testing.T) {
	dir, got := configured(t, "override:\n  - threshold: 70\n  - not a mapping\n", floorStacks(t, shopGroups...))
	if again := reconfigure(t, dir, floorStacks(t, shopGroups...)); again != got {
		t.Errorf("init was not stable:\n%s\nthen\n%s", got, again)
	}
	for _, want := range []string{"threshold: 70", "not a mapping"} {
		if !strings.Contains(got, want) {
			t.Errorf("an item without a path lost %q:\n%s", want, got)
		}
	}
}

func TestConfigureTreatsANullDocumentAsEmpty(t *testing.T) {
	_, got := configured(t, "# nothing\n~\n", floorStacks(t, shopGroups...))
	if !strings.Contains(got, "role-cmd") {
		t.Errorf("a null document gave %q, want the floors", got)
	}
}

func TestConfigureRefusesWhatItCannotMerge(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"a list":        {"- a\n", "is not a mapping"},
		"a scalar":      {"7\n", "is not a mapping"},
		"not YAML":      {"threshold: [1\n", "is not YAML"},
		"two documents": {"a: 1\n---\nb: 2\n", "more than one"},
		"too large":     {"#" + strings.Repeat("x", 1<<20) + "\n", "is larger than"},
	} {
		dir := t.TempDir()
		writeFile(t, dir, coverageConfig, tc.content)
		failure := (Disk{dir: dir}).Configure(t.Context(), floorStacks(t, shopGroups...))
		var failed port.Failed
		if f, ok := failure.(port.Failed); ok {
			failed = f
		}
		if !strings.Contains(failed.Detail, tc.want) || !strings.Contains(failed.Detail, ".testcoverage.yml") {
			t.Errorf("%s: Configure = %v, want a failure naming the file and saying %q", name, failure, tc.want)
		}
		if readFile(t, dir, coverageConfig) != tc.content {
			t.Errorf("%s: init changed a configuration it refused", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "mise.toml")); !os.IsNotExist(err) {
			t.Errorf("%s: init wrote files beside a configuration it refused: %v", name, err)
		}
	}
}

func TestConfigureReportsAConfigurationItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, coverageConfig), 0o700); err != nil {
		t.Fatal(err)
	}
	if failure := (Disk{dir: dir}).Configure(t.Context(), floorStacks(t, shopGroups...)); failure == nil {
		t.Error("Configure of a configuration that is a directory returned no failure")
	}
}

func TestConfigureWritesNoCoverageConfigurationWithoutFloors(t *testing.T) {
	// The same module with floors does get the configuration, so the absence
	// below is the floors' doing and not a Configure that writes nothing.
	withFloors := t.TempDir()
	if failure := (Disk{dir: withFloors}).Configure(t.Context(), floorStacks(t, shopGroups...)); failure != nil {
		t.Fatal(failure)
	}
	if got := readFile(t, withFloors, coverageConfig); !strings.Contains(got, "role-cmd") {
		t.Fatalf("a project with floors got the configuration %q", got)
	}
	dir := t.TempDir()
	if failure := (Disk{dir: dir}).Configure(t.Context(), port.Stacks{Go: true}); failure != nil {
		t.Fatal(failure)
	}
	if _, err := os.Stat(filepath.Join(dir, coverageConfig)); !os.IsNotExist(err) {
		t.Errorf("a project without floors got a coverage configuration: %v", err)
	}
}

func TestConfigurationOfAGoModuleHoldsTheFloorsAndOnlyThen(t *testing.T) {
	withFloors := ConfigurationWithoutNPMLock(floorStacks(t, shopGroups...))
	without := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	manifest, lock := string(withFloors["mise.toml"]), string(withFloors["mise.lock"])
	for _, want := range []string{`"github:vladopajic/go-test-coverage" = "2.23.0"`, "[tasks.coverage]", `run = "sh .anti-slop/coverage.sh"`} {
		if !strings.Contains(manifest, want) {
			t.Errorf("mise.toml lacks %s:\n%s", want, manifest)
		}
	}
	for _, want := range []string{`[tools."github:vladopajic/go-test-coverage"]`, "sha256:5a19fb5858e73888e287bf09930b72f91c44f846826665fc06f17a6bd7cac948",
		"sha256:579d7caf79c91e226e2cd5883e2e05c221773b22461d960cb8be7afd0c4a13b8"} {
		if !strings.Contains(lock, want) {
			t.Errorf("mise.lock lacks %s", want)
		}
	}
	if !strings.HasPrefix(string(withFloors[".anti-slop/coverage.sh"]), "#!/bin/sh\n") {
		t.Errorf("the check's script is %q", withFloors[".anti-slop/coverage.sh"])
	}
	if !strings.HasPrefix(string(withFloors[".anti-slop/coverage-floors.txt"]), port.LayerHeader+"^internal/billing(/.+)?$\n^app$\n^cmd/[^/]*$\n") {
		t.Errorf("the floors file is %q", withFloors[".anti-slop/coverage-floors.txt"])
	}
	for _, name := range []string{".anti-slop/coverage.sh", coverageConfig, ".anti-slop/coverage-floors.txt"} {
		if _, has := without[name]; has {
			t.Errorf("a project without floors got %s", name)
		}
	}
	if strings.Contains(string(without["mise.toml"]), "coverage") || strings.Contains(string(without["mise.lock"]), "go-test-coverage") {
		t.Error("a project without floors names the coverage tool")
	}
}

func TestConfigurationOfAGoModuleWithoutRolesHasNoFloorsFile(t *testing.T) {
	got := ConfigurationWithoutNPMLock(floorStacks(t))
	if _, has := got[".anti-slop/coverage-floors.txt"]; has {
		t.Error("a project with no role got a floors file")
	}
	if !strings.Contains(string(got[coverageConfig]), "package: 0") || got[".anti-slop/coverage.sh"] == nil {
		t.Errorf("a project with no role lacks the report-only check: %q", got[coverageConfig])
	}
}
