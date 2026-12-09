package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port"
	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port/porttest"
)

// analyzerNames is the analyzer commands, in the order the rows list them.
var analyzerNames = []string{"clockpoll", "conditions", "recursion", "suppressions", "funclen", "unitslast"}

// analyzerBindings is the checkers a's Analyzers field binds by command name. It reads the
// field by reflection, so the test builds before the field exists and fails there.
func analyzerBindings(t *testing.T, a adapters) map[string]port.Checker {
	t.Helper()
	field := reflect.ValueOf(a).FieldByName("Analyzers")
	if !field.IsValid() {
		t.Fatal("adapters has no Analyzers field: bind each analyzer row's checker there by name")
	}
	bound, _ := field.Interface().(map[string]port.Checker)
	return bound
}

// analyzerChecker is the real checker diskAdapters binds for the analyzer command name.
func analyzerChecker(t *testing.T, name string) port.Checker {
	t.Helper()
	checker := analyzerBindings(t, diskAdapters())[name]
	if checker == nil {
		t.Fatalf("the disk adapters bind no checker for %s", name)
	}
	return checker
}

// commandOrder is the commands --help lists, in order.
func commandOrder(t *testing.T) []string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"--help"}, &stdout, &stderr, diskAdapters()); code != 0 {
		t.Fatalf("--help exited %d, stderr %q", code, stderr.String())
	}
	var names []string
	listing := false
	for line := range strings.SplitSeq(stdout.String(), "\n") {
		switch {
		case line == "Commands:":
			listing = true
		case listing && strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   "):
			names = append(names, strings.Fields(line)[0])
		}
	}
	return names
}

func TestHelpListsTheCommandsInTheirOrder(t *testing.T) {
	got := strings.Join(commandOrder(t), " ")
	want := "comments clockpoll conditions recursion suppressions funclen init new-tools unitslast version completion"
	if got != want {
		t.Errorf("--help lists %q; want %q", got, want)
	}
	// The order comes from the rows, so commandLine holds no field for an analyzer.
	for _, name := range analyzerNames {
		if _, found := reflect.TypeFor[commandLine]().FieldByName(strings.ToUpper(name[:1]) + name[1:]); found {
			t.Errorf("commandLine has a field for %s: an analyzer is a row, not a field", name)
		}
	}
}

// Embedding keeps the port's failure interface while introducing an unknown type.
type unexpectedCheckerFailure struct{ *port.Failed }

func TestAnalyzersClassifyCheckerFailures(t *testing.T) {
	for _, name := range analyzerNames {
		for _, tc := range []struct {
			kind    string
			failure port.CheckFailure
			code    int
			message string
		}{
			{"load error", &port.Failed{Reason: "invalid source"}, cli.CodeEnvironment,
				"anti-slop: the packages cannot be loaded: invalid source. Check the patterns and that the packages build, then run it again.\n"},
			{"cancelled", &port.Cancelled{}, cli.CodeInterrupted,
				"anti-slop: interrupted before it finished"},
			{"unexpected failure", unexpectedCheckerFailure{&port.Failed{Reason: "unexpected"}}, cli.CodeInternal,
				"anti-slop: cannot check: unexpected"},
		} {
			t.Run(name+" "+tc.kind, func(t *testing.T) {
				checker := porttest.Checker{Failures: map[string]port.CheckFailure{"./...": tc.failure}}
				var stdout, stderr bytes.Buffer
				fake := withFakeCheckers(adapters{}, checker)
				if analyzerBindings(t, fake)[name] == nil {
					t.Fatalf("the fake wiring binds no checker for the row %s", name)
				}
				code := run(t.Context(), []string{name, "./..."}, &stdout, &stderr, fake)
				if code != tc.code || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), tc.message) {
					t.Errorf("%s exited %d, stdout %q, stderr %q; want exit %d and stderr starting %q",
						name, code, stdout.String(), stderr.String(), tc.code, tc.message)
				}
			})
		}
	}
}
