package domain

import (
	"reflect"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// The notices are read by field name, as the vulnerability check's are.
func noticesOf(t *testing.T, stacks port.Stacks, report Report) (bool, bool) {
	t.Helper()
	configured := reflect.ValueOf(stacks).FieldByName("Notices")
	reported := reflect.ValueOf(report).FieldByName("Notices")
	if !configured.IsValid() || !reported.IsValid() {
		t.Fatal("port.Stacks and Report have no Notices field for the licence notices")
	}
	return configured.Bool(), reported.Bool()
}

func TestRunGivesAGoModuleTheLicenceNoticesWhateverItsRoles(t *testing.T) {
	for name, roles := range map[string][]string{"no role": nil, "a declared role": {"cmd=a"}} {
		files := goProject(nil)
		report, failure := Run(t.Context(), files, Request{Roles: roles})
		if failure != nil {
			t.Fatalf("%s: %v", name, failure)
		}
		if configured, reported := noticesOf(t, files.Stacks, report); !configured || !reported {
			t.Errorf("%s: Run configured the notices %v and reported them %v, want both", name, configured, reported)
		}
	}
}

func TestRunGivesAProjectWithoutAGoModNoLicenceNotices(t *testing.T) {
	files := goProject(nil)
	delete(files.Files, "go.mod")
	report, failure := Run(t.Context(), files, Request{})
	if failure != nil {
		t.Fatal(failure)
	}
	if configured, reported := noticesOf(t, files.Stacks, report); configured || reported {
		t.Errorf("a project without a go.mod got the notices %v and reported them %v", configured, reported)
	}
}
