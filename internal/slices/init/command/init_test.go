package command

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/domain"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
)

// failingAfter is a writer that takes n writes and refuses the rest.
type failingAfter struct{ n int }

func (w *failingAfter) Write(p []byte) (int, error) {
	if w.n == 0 {
		return 0, errors.New("closed")
	}
	w.n--
	return len(p), nil
}

// failingOn is a writer that refuses only a write holding its marker, so a failure
// names the one line under test and not whichever line comes after it.
type failingOn struct{ marker string }

func (w *failingOn) Write(p []byte) (int, error) {
	if strings.Contains(string(p), w.marker) {
		return 0, errors.New("closed")
	}
	return len(p), nil
}

func TestPrintRolesSaysNothingWithoutGo(t *testing.T) {
	var out, errs bytes.Buffer
	ui := &cli.UI{Stdout: &out, Stderr: &errs}
	if code := printRoles(ui, domain.Report{}); code != 0 || out.Len() != 0 || errs.Len() != 0 {
		t.Errorf("printRoles = %d, stdout %q, stderr %q, want a quiet success", code, out.String(), errs.String())
	}
}

func TestPrintRolesFailsWhenStdoutFails(t *testing.T) {
	cases := []struct {
		name   string
		report domain.Report
		writes int
	}{
		{"undeclared", domain.Report{Go: true}, 0},
		{"heading", domain.Report{Go: true, Declared: true, Packages: []domain.Package{{Dir: "a"}}}, 0},
		{"package line", domain.Report{Go: true, Declared: true, Packages: []domain.Package{{Dir: "a"}}}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var errs bytes.Buffer
			ui := &cli.UI{Stdout: &failingAfter{n: tc.writes}, Stderr: &errs}
			if code := printRoles(ui, tc.report); code == 0 || !strings.Contains(errs.String(), "closed") {
				t.Errorf("printRoles = %d, stderr %q, want a failure naming the write error", code, errs.String())
			}
		})
	}
}

// TestPrintRolesFailsWhenImportRulesLineFails sets Imports by name: a field is
// looked up where a literal would not build before the field exists.
func TestPrintRolesFailsWhenImportRulesLineFails(t *testing.T) {
	report := domain.Report{Go: true, Declared: true, Packages: []domain.Package{{Dir: "a"}}}
	imports := reflect.ValueOf(&report).Elem().FieldByName("Imports")
	if !imports.IsValid() {
		t.Fatal("domain.Report has no Imports field for the import rules init wrote")
	}
	imports.SetBool(true)
	var errs bytes.Buffer
	ui := &cli.UI{Stdout: &failingAfter{n: 2}, Stderr: &errs}
	if code := printRoles(ui, report); code == 0 || !strings.Contains(errs.String(), "closed") {
		t.Errorf("printRoles = %d, stderr %q, want a failure naming the write error", code, errs.String())
	}
}

// TestPrintRolesReportsImportRulesFailureAsText holds the failure of the
// import rules line to the text form on stderr: a failing stdout cannot carry
// the JSON form, which would leave only the encoder's own error line.
func TestPrintRolesReportsImportRulesFailureAsText(t *testing.T) {
	report := domain.Report{Go: true, Declared: true, Packages: []domain.Package{{Dir: "a"}}}
	reflect.ValueOf(&report).Elem().FieldByName("Imports").SetBool(true)
	var errs bytes.Buffer
	ui := &cli.UI{Stdout: &failingAfter{n: 2}, Stderr: &errs}
	printRoles(ui, report)
	if strings.Count(errs.String(), "\n") != 1 || strings.TrimSpace(errs.String()) == "anti-slop: closed" {
		t.Errorf("stderr %q, want one problem with its fix", errs.String())
	}
}

// TestPrintRolesReportsUndeclaredRolesFailureAsText holds the failure of the
// line about undeclared roles to the text form on stderr, as the import rules
// line is held: a failing stdout cannot carry the JSON form.
func TestPrintRolesReportsUndeclaredRolesFailureAsText(t *testing.T) {
	var errs bytes.Buffer
	ui := &cli.UI{Stdout: &failingAfter{n: 0}, Stderr: &errs}
	printRoles(ui, domain.Report{Go: true})
	if strings.Count(errs.String(), "\n") != 1 || strings.TrimSpace(errs.String()) == "anti-slop: closed" {
		t.Errorf("stderr %q, want one problem with its fix", errs.String())
	}
}

// reportWithFloors sets Floors by name, as the import rules tests do.
func reportWithFloors(t *testing.T, floors bool) domain.Report {
	t.Helper()
	report := domain.Report{Go: true, Declared: true, Packages: []domain.Package{{Dir: "a", Role: "cmd"}}}
	field := reflect.ValueOf(&report).Elem().FieldByName("Floors")
	if !field.IsValid() {
		t.Fatal("domain.Report has no Floors field for the coverage floors init wrote")
	}
	field.SetBool(floors)
	return report
}

func TestPrintRolesSaysWhereTheCoverageFloorsAre(t *testing.T) {
	var out, errs bytes.Buffer
	ui := &cli.UI{Stdout: &out, Stderr: &errs}
	if code := printRoles(ui, reportWithFloors(t, true)); code != 0 || errs.Len() != 0 {
		t.Fatalf("printRoles = %d, stderr %q", code, errs.String())
	}
	want := "Coverage floors: .testcoverage.yml holds each package of a declared role to its own floor of 80%; run mise run coverage.\n"
	if !strings.HasSuffix(out.String(), "\n"+want) {
		t.Errorf("printRoles printed\n%s\nwant it to end with\n%s", out.String(), want)
	}
	out.Reset()
	printRoles(ui, reportWithFloors(t, false))
	if strings.Contains(out.String(), "Coverage floors") {
		t.Errorf("printRoles named floors that init did not write:\n%s", out.String())
	}
}

func TestPrintRolesFailsWhenTheCoverageFloorsLineFails(t *testing.T) {
	var errs bytes.Buffer
	ui := &cli.UI{Stdout: &failingAfter{n: 2}, Stderr: &errs}
	if code := printRoles(ui, reportWithFloors(t, true)); code == 0 || !strings.Contains(errs.String(), "closed") {
		t.Errorf("printRoles = %d, stderr %q, want a failure naming the write error", code, errs.String())
	}
}

func TestPrintJSONReportsTheCoverageFloors(t *testing.T) {
	for _, floors := range []bool{true, false} {
		var out bytes.Buffer
		ui := &cli.UI{Stdout: &out, Stderr: &bytes.Buffer{}}
		if code := (CLI{JSON: true}).printJSON(ui, reportWithFloors(t, floors)); code != 0 {
			t.Fatalf("printJSON = %d", code)
		}
		want := `"floors":false`
		if floors {
			want = `"floors":true`
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("printJSON printed %s, want it to hold %s", out.String(), want)
		}
	}
}

// goModule is a project with a go.mod, which init gives the vulnerability check, or
// without one, which gets none.
func goModule(goMod bool) *porttest.Project {
	files := map[string][]byte{"a/a.go": []byte("package a\n")}
	if goMod {
		files["go.mod"] = []byte("module example.invalid/m\n")
	}
	return &porttest.Project{
		Files:  files,
		Render: func(port.Stacks) map[string][]byte { return map[string][]byte{} },
	}
}

func TestRunSaysWhereTheVulnerabilityCheckIsAndOnlyWhenItWasWritten(t *testing.T) {
	for _, goMod := range []bool{true, false} {
		var out, errs bytes.Buffer
		ui := &cli.UI{Stdout: &out, Stderr: &errs}
		if code := (CLI{}).Run(t.Context(), ui, goModule(goMod)); code != 0 || errs.Len() != 0 {
			t.Fatalf("Run = %d, stderr %q", code, errs.String())
		}
		line := "Vulnerability check: the lint task runs the pinned govulncheck with the Go toolchain go.mod names.\n"
		if got := strings.Contains(out.String(), line); got != goMod {
			t.Errorf("with a go.mod = %v, the output holds the line = %v:\n%s", goMod, got, out.String())
		}
	}
}

func TestRunFailsWhenTheVulnerabilityCheckLineFails(t *testing.T) {
	var errs bytes.Buffer
	ui := &cli.UI{Stdout: &failingOn{marker: "Vulnerability check"}, Stderr: &errs}
	if code := (CLI{}).Run(t.Context(), ui, goModule(true)); code == 0 || !strings.Contains(errs.String(), "closed") {
		t.Errorf("Run = %d, stderr %q, want a failure naming the write error", code, errs.String())
	}
}

func TestRunReportsTheVulnerabilityCheckAsJSON(t *testing.T) {
	for _, goMod := range []bool{true, false} {
		var out bytes.Buffer
		ui := &cli.UI{Stdout: &out, Stderr: &bytes.Buffer{}}
		if code := (CLI{JSON: true}).Run(t.Context(), ui, goModule(goMod)); code != 0 {
			t.Fatalf("Run = %d", code)
		}
		want := fmt.Sprintf(`"vulncheck":%t`, goMod)
		if !strings.Contains(out.String(), want) {
			t.Errorf("Run printed %s, want it to hold %s", out.String(), want)
		}
	}
}

func TestRunSaysHowToWriteTheNoticesOnlyWhenTheyWereWritten(t *testing.T) {
	for _, goMod := range []bool{true, false} {
		var out, errs bytes.Buffer
		ui := &cli.UI{Stdout: &out, Stderr: &errs}
		if code := (CLI{}).Run(t.Context(), ui, goModule(goMod)); code != 0 || errs.Len() != 0 {
			t.Fatalf("Run = %d, stderr %q", code, errs.String())
		}
		line := "Licence notices: mise run notices writes the licences of the dependencies with the pinned go-licenses.\n"
		if got := strings.Contains(out.String(), line); got != goMod {
			t.Errorf("with a go.mod = %v, the output holds the line = %v:\n%s", goMod, got, out.String())
		}
	}
}

func TestRunFailsWhenTheNoticesLineFails(t *testing.T) {
	var errs bytes.Buffer
	ui := &cli.UI{Stdout: &failingOn{marker: "Licence notices"}, Stderr: &errs}
	if code := (CLI{}).Run(t.Context(), ui, goModule(true)); code == 0 || !strings.Contains(errs.String(), "closed") {
		t.Errorf("Run = %d, stderr %q, want a failure naming the write error", code, errs.String())
	}
}

func TestRunReportsTheNoticesAsJSON(t *testing.T) {
	for _, goMod := range []bool{true, false} {
		var out bytes.Buffer
		ui := &cli.UI{Stdout: &out, Stderr: &bytes.Buffer{}}
		if code := (CLI{JSON: true}).Run(t.Context(), ui, goModule(goMod)); code != 0 {
			t.Fatalf("Run = %d", code)
		}
		if want := fmt.Sprintf(`"notices":%t`, goMod); !strings.Contains(out.String(), want) {
			t.Errorf("Run printed %s, want it to hold %s", out.String(), want)
		}
	}
}
