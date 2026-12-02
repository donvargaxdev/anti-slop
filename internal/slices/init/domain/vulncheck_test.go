package domain

import (
	"reflect"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// The checks are read by field name, so the test builds before the field exists.
func flagsOf(t *testing.T, name string, stacks port.Stacks, report Report) (bool, bool) {
	t.Helper()
	configured := reflect.ValueOf(stacks).FieldByName(name)
	reported := reflect.ValueOf(report).FieldByName(name)
	if !configured.IsValid() || !reported.IsValid() {
		t.Fatalf("port.Stacks and Report have no %s field", name)
	}
	return configured.Bool(), reported.Bool()
}

func TestRunGivesAGoModuleTheVulnerabilityCheckAndCoverageWhateverItsRoles(t *testing.T) {
	for name, roles := range map[string][]string{"no role": nil, "a declared role": {"cmd=a"}} {
		files := goProject(nil)
		report, failure := Run(t.Context(), files, Request{Roles: roles})
		if failure != nil {
			t.Fatalf("%s: %v", name, failure)
		}
		for _, field := range []string{"Vulncheck", "Coverage"} {
			if configured, reported := flagsOf(t, field, files.Stacks, report); !configured || !reported {
				t.Errorf("%s: Run configured %s %v and reported it %v, want both", name, field, configured, reported)
			}
		}
	}
}

func TestRunGivesAProjectWithoutAGoModNoVulnerabilityCheckNorCoverage(t *testing.T) {
	files := goProject(nil)
	delete(files.Files, "go.mod")
	report, failure := Run(t.Context(), files, Request{})
	if failure != nil {
		t.Fatal(failure)
	}
	for _, field := range []string{"Vulncheck", "Coverage"} {
		if configured, reported := flagsOf(t, field, files.Stacks, report); configured || reported {
			t.Errorf("a project without a go.mod configured %s %v and reported it %v", field, configured, reported)
		}
	}
}
