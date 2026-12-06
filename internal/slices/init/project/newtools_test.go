package project

import (
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// stacksPinning returns stacks for a project whose binary knows a version to pin. It sets the
// field by name so the test fails, rather than fails to build, where none exists.
func stacksPinning(t *testing.T, version string) port.Stacks {
	t.Helper()
	stacks := port.Stacks{Prose: true}
	field := reflect.ValueOf(&stacks).Elem().FieldByName("Self")
	if !field.IsValid() {
		t.Fatal("Stacks has no Self version to pin")
	}
	field.SetString(version)
	return stacks
}

func TestLintTaskExportsTheMergeBaseTheNewToolsReportReads(t *testing.T) {
	manifest := string(ConfigurationWithoutNPMLock(port.Stacks{Prose: true})["mise.toml"])
	for _, want := range []string{
		"merge_base=$(git merge-base HEAD \"$default_ref\")\n",
		"SHELL=$(command -v sh)",
		"export ANTI_SLOP_MERGE_BASE=$merge_base\nexec reviewdog -conf .reviewdog.yml",
	} {
		if !strings.Contains(manifest, want) {
			t.Errorf("the lint task does not export the merge base, missing %q:\n%s", want, manifest)
		}
	}
}

func TestLintTaskSetsShellBeforeItsFirstReviewdogRun(t *testing.T) {
	manifest := string(ConfigurationWithoutNPMLock(port.Stacks{Prose: true})["mise.toml"])
	shell := strings.Index(manifest, "\nexport SHELL\n")
	reviewdog := strings.Index(manifest, "reviewdog -conf")
	if shell < 0 || reviewdog < 0 {
		t.Fatalf("the lint task lacks an export of SHELL or a reviewdog run:\n%s", manifest)
	}
	if shell > reviewdog {
		t.Errorf("the lint task runs reviewdog before it sets SHELL, so it fails on Windows:\n%s", manifest)
	}
}

func TestConfigurationWithAVersionToPinHoldsTheNewToolsReport(t *testing.T) {
	got := ConfigurationWithoutNPMLock(stacksPinning(t, "1.2.3"))
	if !strings.Contains(string(got[".reviewdog.yml"]), `anti-slop new-tools --base "$ANTI_SLOP_MERGE_BASE"`) {
		t.Errorf(".reviewdog.yml holds no new-tools runner:\n%s", got[".reviewdog.yml"])
	}
	if !strings.Contains(string(got["mise.toml"]), `go:github.com/donvargaxdev/anti-slop/cmd/anti-slop" = "1.2.3"`) {
		t.Errorf("mise.toml does not pin anti-slop at the exact version:\n%s", got["mise.toml"])
	}
}

func TestConfigurationWithoutAVersionToPinHoldsNoNewToolsReport(t *testing.T) {
	pinned := ConfigurationWithoutNPMLock(stacksPinning(t, "1.2.3"))
	if !strings.Contains(string(pinned[".reviewdog.yml"]), "new-tools") {
		t.Fatal("the report is absent even with a version to pin, so its absence proves nothing")
	}
	got := ConfigurationWithoutNPMLock(port.Stacks{Prose: true})
	for _, name := range []string{"mise.toml", "mise.lock", ".reviewdog.yml"} {
		if strings.Contains(string(got[name]), "new-tools") || strings.Contains(string(got[name]), "anti-slop/cmd") {
			t.Errorf("%s names a report that has no anti-slop to run it:\n%s", name, got[name])
		}
	}
}
