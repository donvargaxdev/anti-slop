package project

import (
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

func TestMergedHooksHoldTheSecretScanOnlyBeforeACommit(t *testing.T) {
	scan := "mise exec -- gitleaks git --staged --redact --verbose --no-banner --no-color"
	files := ConfigurationWithoutNPMLock(port.Stacks{Prose: true, Hooks: &port.Hooks{PreCommit: []string{port.GoFormatCommand, scan}}})
	if !strings.Contains(string(files["mise.toml"]), `"github:gitleaks/gitleaks" = "8.30.1"`) {
		t.Errorf("the hook runs gitleaks through mise, which does not pin it:\n%s", files["mise.toml"])
	}
	text := string(files[port.HooksFile])
	commit, push, _ := strings.Cut(text, `[hook "anti-slop-pre-push"]`)
	if !strings.Contains(commit, "gofmt") || !strings.Contains(commit, "&& "+scan) {
		t.Errorf("the pre-commit hook does not scan after formatting:\n%s", commit)
	}
	if strings.Contains(push, "gitleaks") {
		t.Errorf("the pre-push hook scans:\n%s", push)
	}
}
