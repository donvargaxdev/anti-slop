package domain

import (
	"reflect"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// The notices are read by field name, as the vulnerability check's are: Stacks.Notices is the
// module path the task names ("" for none) and Report.Notices is whether it was written.
func noticesOf(t *testing.T, stacks port.Stacks, report Report) (string, bool) {
	t.Helper()
	configured := reflect.ValueOf(stacks).FieldByName("Notices")
	reported := reflect.ValueOf(report).FieldByName("Notices")
	if !configured.IsValid() || !reported.IsValid() {
		t.Fatal("port.Stacks and Report have no Notices field for the notices task")
	}
	return configured.String(), reported.Bool()
}

func TestRunGivesAGoModuleTheNoticesTaskNamingItsModule(t *testing.T) {
	for name, roles := range map[string][]string{"no role": nil, "a declared role": {"cmd=a"}} {
		files := goProject(nil)
		report, failure := Run(t.Context(), files, Request{Roles: roles})
		if failure != nil {
			t.Fatalf("%s: %v", name, failure)
		}
		if module, reported := noticesOf(t, files.Stacks, report); module != "example.test/m" || !reported {
			t.Errorf("%s: Run configured the notices for %q and reported %v, want example.test/m and true", name, module, reported)
		}
	}
}

func TestRunGivesAProjectWithoutAGoModNoNotices(t *testing.T) {
	files := goProject(nil)
	delete(files.Files, "go.mod")
	report, failure := Run(t.Context(), files, Request{})
	if failure != nil {
		t.Fatal(failure)
	}
	if module, reported := noticesOf(t, files.Stacks, report); module != "" || reported {
		t.Errorf("a project without a go.mod got the notices for %q and reported %v", module, reported)
	}
}

func TestRunLetsThroughToTheNoticesOnlyAModulePath(t *testing.T) {
	for module, want := range map[string]string{
		"example.com/a-b_c.d~e/v2": "example.com/a-b_c.d~e/v2",
		"A0z":                      "A0z",
		"/":                        "/",
		"-flag":                    "",
		"a;b":                      "",
		"a$(b)":                    "",
		"a'b":                      "",
		"a`b":                      "",
		"a@b":                      "",
		"a{b":                      "",
		"a[b":                      "",
		"a:b":                      "",
		"a\x7fb":                   "",
		"é":                        "",
	} {
		files := goProject(nil)
		files.Files["go.mod"] = []byte("module `" + module + "`\n")
		report, failure := Run(t.Context(), files, Request{})
		if failure != nil {
			t.Fatalf("%q: %v", module, failure)
		}
		if got, reported := noticesOf(t, files.Stacks, report); got != want || reported != (want != "") {
			t.Errorf("module %q: the notices name %q and were reported %v, want %q", module, got, reported, want)
		}
	}
}
