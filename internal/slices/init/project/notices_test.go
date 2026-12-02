package project

import (
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestConfigurationOfAGoModuleHoldsTheLicenceNoticesAndOnlyThen(t *testing.T) {
	with := ConfigurationWithoutNPMLock(noticesStacks(t))
	without := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	manifest, lock := string(with["mise.toml"]), string(with["mise.lock"])
	for _, want := range []string{`"go:github.com/google/go-licenses/v2" = "2.0.1"`, "h1:ti+9bi5o7DKbeeg5eBb/uZTgsaPNoJaLCh93cRcXsW8=",
		"[tasks.notices]", `run = "sh .anti-slop/notices.sh"`} {
		if !strings.Contains(manifest, want) {
			t.Errorf("mise.toml lacks %s:\n%s", want, manifest)
		}
	}
	if want := "[[tools.\"go:github.com/google/go-licenses/v2\"]]\nversion = \"2.0.1\"\n"; !strings.Contains(lock, want) {
		t.Errorf("mise.lock lacks %q:\n%s", want, lock)
	}
	script := string(with[".anti-slop/notices.sh"])
	if !strings.HasPrefix(script, "#!/bin/sh\n") || !strings.Contains(script, `"v2.0.1 h1:ti+9bi5o7DKbeeg5eBb/uZTgsaPNoJaLCh93cRcXsW8="`) ||
		!strings.Contains(script, "go-licenses save") || strings.Contains(script, "@VERSION@") || strings.Contains(script, "@SUM@") {
		t.Errorf("the notices script is not the pinned one:\n%s", script)
	}
	if _, has := without[".anti-slop/notices.sh"]; has {
		t.Error("a project without the notices got their script")
	}
	for _, name := range []string{"mise.toml", "mise.lock"} {
		if got := string(without[name]); strings.Contains(got, "go-licenses") || strings.Contains(got, "notices") {
			t.Errorf("a project without the notices names them in %s", name)
		}
	}
}

func TestConfigureWritesTheNoticesScriptAndRefusesAnotherOneInItsPlace(t *testing.T) {
	dir := t.TempDir()
	stacks := noticesStacks(t)
	if failure := (Disk{dir: dir}).Configure(t.Context(), stacks); failure != nil {
		t.Fatalf("Configure: %v", failure)
	}
	if got := readFile(t, dir, ".anti-slop/notices.sh"); !strings.Contains(got, "github.com/google/go-licenses/v2 v2.0.1") {
		t.Errorf("Configure wrote the script %q", got)
	}
	writeFile(t, dir, ".anti-slop/notices.sh", "#!/bin/sh\nexit 0\n")
	failure := (Disk{dir: dir}).Configure(t.Context(), stacks)
	if failure == nil || !strings.Contains(failure.Error(), ".anti-slop/notices.sh already exists and differs") {
		t.Errorf("Configure over another script = %v, want a refusal", failure)
	}
}

// noticesStacks is a Go module's stacks with the notices set by field name.
func noticesStacks(t *testing.T) port.Stacks {
	t.Helper()
	stacks := port.Stacks{Go: true}
	field := reflect.ValueOf(&stacks).Elem().FieldByName("Notices")
	if !field.IsValid() {
		t.Fatal("port.Stacks has no Notices field for the licence notices")
	}
	field.SetBool(true)
	return stacks
}

func TestEachBuiltToolCarriesItsOwnChecksumCommentOnly(t *testing.T) {
	vuln := string(ConfigurationWithoutNPMLock(vulncheckStacks(t))["mise.toml"])
	licences := string(ConfigurationWithoutNPMLock(noticesStacks(t))["mise.toml"])
	if got := strings.Count(vuln, "whose go.sum checksum is"); got != 1 || strings.Contains(vuln, "go-licenses") {
		t.Errorf("the vulnerability check's mise.toml has %d checksum comments, or names go-licenses:\n%s", got, vuln)
	}
	if got := strings.Count(licences, "whose go.sum checksum is"); got != 1 || strings.Contains(licences, "golang.org/x/vuln") {
		t.Errorf("the notices' mise.toml has %d checksum comments, or names the vulnerability check:\n%s", got, licences)
	}
	plain := string(ConfigurationWithoutNPMLock(port.Stacks{Go: true})["mise.toml"])
	if strings.Contains(plain, "go.sum checksum") {
		t.Errorf("a project with neither tool carries a checksum comment:\n%s", plain)
	}
}
