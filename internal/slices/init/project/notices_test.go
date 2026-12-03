package project

import (
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestConfigurationOfAGoModuleHoldsTheNoticesTaskAndOnlyThen(t *testing.T) {
	with := ConfigurationWithoutNPMLock(noticesStacks(t, "example.invalid/m"))
	without := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	manifest, lock := string(with["mise.toml"]), string(with["mise.lock"])
	for _, want := range []string{
		`"go:github.com/google/go-licenses/v2" = "2.0.1"`,
		"h1:ti+9bi5o7DKbeeg5eBb/uZTgsaPNoJaLCh93cRcXsW8=",
		"[tasks.notices]\n",
		"run = \"GOROOT=$(go env GOROOT) go-licenses save ./... --save_path third_party/licenses --force --ignore example.invalid/m\"\n",
	} {
		if !strings.Contains(manifest, want) {
			t.Errorf("mise.toml lacks %s:\n%s", want, manifest)
		}
	}
	if want := "[[tools.\"go:github.com/google/go-licenses/v2\"]]\nversion = \"2.0.1\"\n"; !strings.Contains(lock, want) {
		t.Errorf("mise.lock lacks %q:\n%s", want, lock)
	}
	for name := range with {
		if strings.HasPrefix(name, ".anti-slop/") && strings.Contains(string(with[name]), "go-licenses") {
			t.Errorf("%s holds the notices", name)
		}
	}
	for _, name := range []string{"mise.toml", "mise.lock"} {
		if got := string(without[name]); strings.Contains(got, "go-licenses") || strings.Contains(got, "notices") {
			t.Errorf("a project without the notices names them in %s:\n%s", name, got)
		}
	}
}

// noticesStacks is a Go module's stacks with the notices module set by field name.
func noticesStacks(t *testing.T, module string) port.Stacks {
	t.Helper()
	stacks := port.Stacks{Go: true}
	field := reflect.ValueOf(&stacks).Elem().FieldByName("Notices")
	if !field.IsValid() {
		t.Fatal("port.Stacks has no Notices field for the notices task")
	}
	field.SetString(module)
	return stacks
}
