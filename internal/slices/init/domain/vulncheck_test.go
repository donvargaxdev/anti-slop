package domain

import (
	"reflect"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// The check is read by field name, as the floors tests read theirs.
func vulncheckOf(t *testing.T, stacks port.Stacks, report Report) (bool, bool) {
	t.Helper()
	configured := reflect.ValueOf(stacks).FieldByName("Vulncheck")
	reported := reflect.ValueOf(report).FieldByName("Vulncheck")
	if !configured.IsValid() || !reported.IsValid() {
		t.Fatal("port.Stacks and Report have no Vulncheck field for the vulnerability check")
	}
	return configured.Bool(), reported.Bool()
}

func TestRunGivesAGoModuleTheVulnerabilityCheckWhateverItsRoles(t *testing.T) {
	for name, roles := range map[string][]string{"no role": nil, "a declared role": {"cmd=a"}} {
		files := goProject(nil)
		report, failure := Run(t.Context(), files, Request{Roles: roles})
		if failure != nil {
			t.Fatalf("%s: %v", name, failure)
		}
		if configured, reported := vulncheckOf(t, files.Stacks, report); !configured || !reported {
			t.Errorf("%s: Run configured the check %v and reported it %v, want both", name, configured, reported)
		}
	}
}

func TestRunGivesAProjectWithoutAGoModNoVulnerabilityCheck(t *testing.T) {
	files := goProject(nil)
	delete(files.Files, "go.mod")
	report, failure := Run(t.Context(), files, Request{})
	if failure != nil {
		t.Fatal(failure)
	}
	if configured, reported := vulncheckOf(t, files.Stacks, report); configured || reported {
		t.Errorf("a project without a go.mod got the check %v and reported it %v", configured, reported)
	}
}
