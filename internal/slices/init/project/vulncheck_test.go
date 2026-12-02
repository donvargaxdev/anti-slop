package project

import (
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestConfigurationOfAGoModuleHoldsTheVulnerabilityCheckAndOnlyThen(t *testing.T) {
	with := ConfigurationWithoutNPMLock(vulncheckStacks(t))
	without := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	manifest, lock, runners := string(with["mise.toml"]), string(with["mise.lock"]), string(with[".reviewdog.yml"])
	for _, want := range []string{`"go:golang.org/x/vuln/cmd/govulncheck" = "1.9.0"`, "h1:12VaqnI9kJfqwRoPptxoqsUhQtdfrSbdksT7X/KY/sc="} {
		if !strings.Contains(manifest, want) {
			t.Errorf("mise.toml lacks %s:\n%s", want, manifest)
		}
	}
	if want := "[[tools.\"go:golang.org/x/vuln/cmd/govulncheck\"]]\nversion = \"1.9.0\"\n"; !strings.Contains(lock, want) {
		t.Errorf("mise.lock lacks %q:\n%s", want, lock)
	}
	if want := "  govulncheck:\n    cmd: sh .anti-slop/govulncheck.sh\n    errorformat: [\"%f:%l:%c: %m\"]\n"; !strings.Contains(runners, want) {
		t.Errorf(".reviewdog.yml lacks %q:\n%s", want, runners)
	}
	script := string(with[".anti-slop/govulncheck.sh"])
	if !strings.HasPrefix(script, "#!/bin/sh\n") || !strings.Contains(script, `"v1.9.0 h1:12VaqnI9kJfqwRoPptxoqsUhQtdfrSbdksT7X/KY/sc="`) ||
		strings.Contains(script, "@") {
		t.Errorf("the check's script is not the pinned one:\n%s", script)
	}
	if _, has := without[".anti-slop/govulncheck.sh"]; has {
		t.Error("a project without the check got its script")
	}
	for _, name := range []string{"mise.toml", "mise.lock", ".reviewdog.yml"} {
		if strings.Contains(string(without[name]), "govulncheck") {
			t.Errorf("a project without the check names it in %s", name)
		}
	}
}

func TestConfigureWritesTheVulnerabilityCheckAndRefusesAnotherOneInItsPlace(t *testing.T) {
	dir := t.TempDir()
	stacks := vulncheckStacks(t)
	if failure := (Disk{dir: dir}).Configure(t.Context(), stacks); failure != nil {
		t.Fatalf("Configure: %v", failure)
	}
	if got := readFile(t, dir, ".anti-slop/govulncheck.sh"); !strings.Contains(got, "golang.org/x/vuln v1.9.0") {
		t.Errorf("Configure wrote the script %q", got)
	}
	writeFile(t, dir, ".anti-slop/govulncheck.sh", "#!/bin/sh\nexit 0\n")
	failure := (Disk{dir: dir}).Configure(t.Context(), stacks)
	if failure == nil || !strings.Contains(failure.Error(), ".anti-slop/govulncheck.sh already exists and differs") {
		t.Errorf("Configure over another script = %v, want a refusal", failure)
	}
}

// vulncheckStacks is a Go module's stacks with the vulnerability check set by field name.
func vulncheckStacks(t *testing.T) port.Stacks {
	t.Helper()
	stacks := port.Stacks{Go: true}
	field := reflect.ValueOf(&stacks).Elem().FieldByName("Vulncheck")
	if !field.IsValid() {
		t.Fatal("port.Stacks has no Vulncheck field for the vulnerability check")
	}
	field.SetBool(true)
	return stacks
}
