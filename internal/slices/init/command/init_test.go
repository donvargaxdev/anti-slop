package command

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/domain"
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
