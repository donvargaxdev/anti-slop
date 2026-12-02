package project

import (
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestConfigurationOfAGoModuleHoldsTheVulnerabilityCheckAndOnlyThen(t *testing.T) {
	with := ConfigurationWithoutNPMLock(port.Stacks{Go: true, Vulncheck: true})
	without := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	manifest, lock, runners := string(with["mise.toml"]), string(with["mise.lock"]), string(with[".reviewdog.yml"])
	if want := `"go:golang.org/x/vuln/cmd/govulncheck" = "1.9.0"`; !strings.Contains(manifest, want) {
		t.Errorf("mise.toml lacks %s:\n%s", want, manifest)
	}
	if strings.Contains(manifest, "h1:") {
		t.Errorf("mise.toml holds a checksum init checks nothing with:\n%s", manifest)
	}
	if want := "[[tools.\"go:golang.org/x/vuln/cmd/govulncheck\"]]\nversion = \"1.9.0\"\n"; !strings.Contains(lock, want) {
		t.Errorf("mise.lock lacks %q:\n%s", want, lock)
	}
	if want := "  govulncheck:\n    cmd: govulncheck ./... || [ $? -eq 3 ]\n    errorformat: [\"%.%#: %f:%l:%c: %m\"]\n"; !strings.Contains(runners, want) {
		t.Errorf(".reviewdog.yml lacks %q:\n%s", want, runners)
	}
	for name := range with {
		if strings.HasSuffix(name, ".sh") {
			t.Errorf("the configuration holds the script %s", name)
		}
	}
	for _, name := range []string{"mise.toml", "mise.lock", ".reviewdog.yml"} {
		if strings.Contains(string(without[name]), "govulncheck") {
			t.Errorf("a project without the check names it in %s", name)
		}
	}
}

func TestConfigurationOfAGoModuleHoldsTheReportOnlyCoverageTaskAndOnlyThen(t *testing.T) {
	with := ConfigurationWithoutNPMLock(coverageStacks(t))
	without := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	want := "\n[tasks.coverage]\ndescription = \"Print each package's test coverage\"\nrun = \"go test -cover ./...\"\n"
	if manifest := string(with["mise.toml"]); !strings.Contains(manifest, want) {
		t.Errorf("mise.toml lacks %q:\n%s", want, manifest)
	}
	if manifest := string(without["mise.toml"]); strings.Contains(manifest, "coverage") {
		t.Errorf("a project without the task names coverage:\n%s", manifest)
	}
	for _, name := range []string{".testcoverage.yml", ".anti-slop/coverage.sh", ".anti-slop/coverage-floors.txt"} {
		if _, has := with[name]; has {
			t.Errorf("the configuration holds %s", name)
		}
	}
	for _, name := range []string{"mise.toml", "mise.lock"} {
		if strings.Contains(string(with[name]), "go-test-coverage") {
			t.Errorf("%s pins the coverage tool of the floors", name)
		}
	}
	for name := range with {
		if strings.HasSuffix(name, ".sh") {
			t.Errorf("the configuration holds the script %s", name)
		}
	}
}

// coverageStacks is a Go module's stacks with the coverage task set by field name.
func coverageStacks(t *testing.T) port.Stacks {
	t.Helper()
	stacks := port.Stacks{Go: true}
	field := reflect.ValueOf(&stacks).Elem().FieldByName("Coverage")
	if !field.IsValid() {
		t.Fatal("port.Stacks has no Coverage field for the coverage task")
	}
	field.SetBool(true)
	return stacks
}
