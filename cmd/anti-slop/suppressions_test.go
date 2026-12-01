package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port"
	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port/porttest"
)

// The module is written here: a //nolint comment in a file of the repository would be a
// suppression of its own import rules.
func TestSuppressionsOfTheImportRules(t *testing.T) {
	const blanket = "suppressions: a //nolint with no linter named suppresses every rule, the import rules included: name the linter"
	const imports = "suppressions: //nolint:depguard suppresses the import rules: change the import or the declared roles instead"
	catch := []struct{ comment, reason string }{
		{"NOLINT", blanket},
		{"NOLINT // the reason", blanket},
		{"// nolint", blanket},
		{"NOLINT:all", blanket},
		{"NOLINT:gosec,all", blanket},
		{"NOLINT:ALL", blanket},
		{"/* nolint */", blanket},
		{"NOLINT:depguard", imports},
		{"NOLINT:gosec,depguard", imports},
		{"NOLINT:depguard // the reason", imports},
		{"NOLINT : DepGuard", imports},
		{"NOLINT:gosec , depguard ,", imports},
	}
	leave := []string{
		"NOLINT:gosec // the argument is checked at its edge",
		"NOLINT:gosec,errcheck // both are checked elsewhere",
		"NOLINT:depguardx", "NOLINT:xdepguard", "NOLINT:alll", "NOLINTED", "NOLINTLINT", "NOLINT:",
		"// not nolint at all", "// see NOLINT:depguard",
	}
	var source, want strings.Builder
	source.WriteString("package p\n\n")
	for i, c := range catch {
		fmt.Fprintf(&source, "var a = 1 %s\n", c.comment)
		fmt.Fprintf(&want, "p.go:%d:11: %s\n", i+3, c.reason)
	}
	source.WriteString("\nNOLINT:gosec,depguard\nfunc d() {}\n")
	fmt.Fprintf(&want, "p.go:%d:1: %s\n", len(catch)+4, imports)
	var clean strings.Builder
	clean.WriteString("package p\n\n")
	for _, c := range leave {
		fmt.Fprintf(&clean, "var a = 1 %s\n", c)
	}
	for _, tc := range []struct{ name, source, want string }{
		{"catch", source.String(), want.String()},
		{"leave", clean.String(), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			code := strings.ReplaceAll(tc.source, "NOLINT", "//nolint")
			for name, data := range map[string]string{"go.mod": "module example.test/m\n\ngo 1.27\n", "p.go": code} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir)
			var stdout, stderr bytes.Buffer
			status := run(t.Context(), []string{"suppressions", "./..."}, &stdout, &stderr, diskAdapters())
			if status != 0 || stderr.Len() != 0 || stdout.String() != tc.want {
				t.Errorf("suppressions exited %d, stdout %q, stderr %q; want success, stdout %q and no stderr",
					status, stdout.String(), stderr.String(), tc.want)
			}
		})
	}
}

type unexpectedSuppressionsFailure struct{ *port.Failed }

func TestSuppressionsClassifiesCheckerFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure port.CheckFailure
		code    int
		message string
	}{
		{"load error", &port.Failed{Reason: "invalid source"}, cli.CodeEnvironment,
			"the packages cannot be loaded: invalid source"},
		{"cancelled", &port.Cancelled{}, cli.CodeInterrupted, "interrupted before it finished"},
		{"unexpected failure", unexpectedSuppressionsFailure{&port.Failed{Reason: "unexpected"}}, cli.CodeInternal,
			"cannot check: unexpected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checker := porttest.Checker{Failures: map[string]port.CheckFailure{"./...": tc.failure}}
			var stdout, stderr bytes.Buffer
			code := run(t.Context(), []string{"suppressions", "./..."},
				&stdout, &stderr, withFakeCheckers(adapters{}, checker))
			if code != tc.code || stdout.Len() != 0 || !strings.Contains(stderr.String(), "anti-slop: "+tc.message) {
				t.Errorf("suppressions exited %d, stdout %q, stderr %q; want exit %d and error containing %q",
					code, stdout.String(), stderr.String(), tc.code, tc.message)
			}
		})
	}
}
