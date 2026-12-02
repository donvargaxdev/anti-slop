package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port"
	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port/porttest"
)

func TestClockpollReportsOnlyTestFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for name, source := range map[string]string{
		"go.mod":    "module example.test/m\n\ngo 1.27\n",
		"p.go":      "package p\n\nimport \"time\"\n\nfunc wait(d time.Time) {\n\tfor time.Now().Before(d) {\n\t}\n}\n",
		"p_test.go": "package p\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestWait(t *testing.T) {\n\tfor time.Since(time.Time{}) < 1 {\n\t}\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	code := run(t.Context(), []string{"clockpoll", "./..."}, &stdout, &stderr, diskAdapters())
	want := "p_test.go:9:2: clockpoll: loop condition polls the wall clock with time.Since\n"
	if code != 0 || stdout.String() != want || stderr.String() != "" {
		t.Errorf("clockpoll ./... = exit %d, stdout %q, stderr %q; want exit 0, stdout %q, and empty stderr", code, stdout.String(), stderr.String(), want)
	}
}

func TestClockpollCheckerContract(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for name, source := range map[string]string{
		"go.mod":              "module example.test/m\n\ngo 1.27\n",
		"catch/catch_test.go": "package catch\n\nimport \"time\"\n\nfunc poll() {\n\tfor time.Now().IsZero() {\n\t}\n\tfor time.Since(time.Time{}) < 1 {\n\t}\n}\n",
		"leave/leave.go":      "package leave\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	porttest.CheckerContract(t, func() porttest.CheckerCase {
		return porttest.CheckerCase{
			Checker: clockpollChecker(t),
			Clean:   "./leave",
			Dirty:   "./catch",
			Broken:  "./missing",
		}
	})
}

// Embedding keeps the port's failure interface while introducing an unknown type.
type clockpollUnexpectedFailure struct{ *port.Failed }

func TestClockpollClassifyCheckerFailures(t *testing.T) {
	classify := clockpollClassifier(t)
	for _, tc := range []struct {
		failure error
		code    int
		rule    string
	}{
		{&port.Failed{Reason: "invalid source"}, cli.CodeEnvironment, "clockpoll.check-failed"},
		{&port.Cancelled{}, cli.CodeInterrupted, "interrupted"},
		{clockpollUnexpectedFailure{&port.Failed{Reason: "unexpected"}}, cli.CodeInternal, "internal"},
	} {
		problems, ok := classify(tc.failure)
		if !ok || len(problems) != 1 || problems[0].Code != tc.code || problems[0].Rule != tc.rule {
			t.Errorf("Classify(%T) = %v, %v; want one problem with code %d and rule %q", tc.failure, problems, ok, tc.code, tc.rule)
		}
	}
}

func TestClockpollClassifyDeclinesUnrelatedErrors(t *testing.T) {
	if problems, ok := clockpollClassifier(t)(errors.New("unrelated")); ok || problems != nil {
		t.Errorf("Classify(unrelated) = %v, %v; want nil, false", problems, ok)
	}
}

func clockpollClassifier(t *testing.T) cli.Classifier {
	t.Helper()
	field := reflect.ValueOf(commandLine{}).FieldByName("Clockpoll")
	if !field.IsValid() {
		t.Fatal("the command line has no clockpoll command")
	}
	return field.Interface().(interface {
		Classify(error) ([]*cli.Problem, bool)
	}).Classify
}

func clockpollChecker(t *testing.T) port.Checker {
	t.Helper()
	field := reflect.ValueOf(diskAdapters()).FieldByName("Clockpoll")
	if !field.IsValid() {
		t.Fatal("the adapters bind no clockpoll checker")
	}
	return field.Interface().(port.Checker)
}
