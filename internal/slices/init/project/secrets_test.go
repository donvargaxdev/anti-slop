package project

import (
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestConfigurationOfEveryProjectPinsGitleaksAndHoldsTheSecretsTask(t *testing.T) {
	for name, stacks := range map[string]port.Stacks{
		"a Go module":       {Go: true, Notices: "example.invalid/m"},
		"a prose project":   {Prose: true},
		"a TypeScript only": {TypeScript: true},
	} {
		files := ConfigurationWithoutNPMLock(stacks)
		manifest, lock := string(files["mise.toml"]), string(files["mise.lock"])
		for _, want := range []string{
			`"github:gitleaks/gitleaks" = "8.30.1"`,
			"[tasks.secrets]\n",
			"run = \"gitleaks git --redact --verbose --no-banner --no-color\"\n",
		} {
			if !strings.Contains(manifest, want) {
				t.Errorf("%s: mise.toml lacks %s:\n%s", name, want, manifest)
			}
		}
		for _, want := range []string{
			"[[tools.\"github:gitleaks/gitleaks\"]]\nversion = \"8.30.1\"\n",
			"https://github.com/gitleaks/gitleaks/releases/download/v8.30.1/gitleaks_8.30.1_linux_x64.tar.gz",
			"sha256:551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb",
			"sha256:b95f5e4f5c425cedca7ee203d9afd29597e692c4924a12ed42f970537c72cc0f",
		} {
			if !strings.Contains(lock, want) {
				t.Errorf("%s: mise.lock lacks %q", name, want)
			}
		}
		for file := range files {
			if strings.HasPrefix(file, ".anti-slop/") && strings.HasSuffix(file, ".sh") || file == ".gitleaks.toml" {
				t.Errorf("%s: init wrote %s, which it does not own", name, file)
			}
		}
	}
}

// goModuleStacks are the stacks of a project with Go source, a go.mod and the hooks. It sets
// GoModule by name, so the test builds before the field exists and fails, naming it, until it does.
func goModuleStacks(t *testing.T) port.Stacks {
	t.Helper()
	stacks := port.Stacks{Go: true, Hooks: &port.Hooks{}}
	field := reflect.ValueOf(&stacks).Elem().FieldByName("GoModule")
	if !field.IsValid() {
		t.Fatal("port.Stacks has no GoModule field for the Go hook commands")
	}
	field.SetBool(true)
	return stacks
}

func TestHooksHoldTheSecretScanOnlyBeforeACommitAndAfterTheFormatter(t *testing.T) {
	scan := "mise exec -- gitleaks git --staged --redact --verbose --no-banner --no-color"
	for name, tc := range map[string]struct {
		stacks   port.Stacks
		goModule bool
	}{
		"a Go module": {goModuleStacks(t), true},
		"no go.mod":   {port.Stacks{Prose: true, Hooks: &port.Hooks{}}, false},
	} {
		files := ConfigurationWithoutNPMLock(tc.stacks)
		if !strings.Contains(string(files["mise.toml"]), `"github:gitleaks/gitleaks" = "8.30.1"`) {
			t.Errorf("%s: the hook runs gitleaks through mise, which does not pin it:\n%s", name, files["mise.toml"])
		}
		commit, push, _ := strings.Cut(string(files[port.HooksFile]), `[hook "anti-slop-pre-push"]`)
		if !strings.Contains(commit, scan) {
			t.Errorf("%s: the pre-commit hook does not scan:\n%s", name, commit)
		}
		if tc.goModule && !strings.Contains(commit, "gofmt") {
			t.Errorf("%s: the pre-commit hook does not format:\n%s", name, commit)
		}
		if tc.goModule && strings.Index(commit, "gofmt") > strings.Index(commit, scan) {
			t.Errorf("%s: the pre-commit hook scans before it formats:\n%s", name, commit)
		}
		if strings.Contains(push, "gitleaks") {
			t.Errorf("%s: the pre-push hook scans:\n%s", name, push)
		}
	}
}
