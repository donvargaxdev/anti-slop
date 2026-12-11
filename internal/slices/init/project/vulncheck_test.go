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

func TestConfigurationOfAGoModuleHoldsTheCoverageFloorsTaskAndOnlyThen(t *testing.T) {
	with := ConfigurationWithoutNPMLock(coverageStacks(t))
	without := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	want := "\n[tasks.coverage]\ndescription = \"Hold each package's test coverage to its floor\"\nrun = \"itos-cc coverage floors\"\n"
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

func TestConfigurationPinsItosCCOnlyWithTheCoverageTask(t *testing.T) {
	with := ConfigurationWithoutNPMLock(coverageStacks(t))
	for name, want := range map[string][]string{
		"mise.toml": {"\"github:donvargax/itos-cc\" = \"0.62.0\"\n"},
		"mise.lock": {
			"[[tools.\"github:donvargax/itos-cc\"]]\nversion = \"0.62.0\"\nbackend = \"github:donvargax/itos-cc\"\nspecifiers = [\"0.62.0\"]\n",
			"[tools.\"github:donvargax/itos-cc\".\"platforms.windows-x64\"]\nchecksum = \"sha256:29becb3f87741465443f67105097e928788bb27222478e9e627597a3f6812556\"\n" +
				"url = \"https://github.com/donvargax/itos-cc/releases/download/v0.62.0/itos-cc-0.62.0-windows-amd64.zip\"\n",
			"checksum = \"sha256:e4727d25aa12c8ce806a90be60589e1537654000e7b9dcc010329c7f70b01947\"\n",
			"checksum = \"sha256:436b3f05ba528cefcb050808061f0009eda4e3e79e97df5f197c18e85988ddfd\"\n",
			"checksum = \"sha256:3debbdd3d9a1bebb4acbbc51b7580982c0c298dbfe840b7c1a7a616bdb9be601\"\n",
		},
	} {
		for _, text := range want {
			if !strings.Contains(string(with[name]), text) {
				t.Errorf("%s lacks %q:\n%s", name, text, with[name])
			}
		}
	}
	without := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	for _, name := range []string{"mise.toml", "mise.lock"} {
		if strings.Contains(string(without[name]), "itos-cc") {
			t.Errorf("%s pins itos-cc for a project without the coverage task", name)
		}
	}
}
