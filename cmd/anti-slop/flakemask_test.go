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

const retryTest = `package catch

import "testing"

func TestRetry(t *testing.T) {
	for {
		var err error
		if err == nil {
			break
		}
	}
	if err := error(nil); err != nil {
		t.Skip("flaky")
	}
}
`

const stableTest = `package leave

import "testing"

func TestStable(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
}
`

func TestReportsFlakeMasking(t *testing.T) {
	flakemaskModule(t)
	writeFlakemaskFile(t, "catch/catch_test.go", retryTest)
	writeFlakemaskFile(t, "catch/catch.go", "package catch\n")
	writeFlakemaskFile(t, "leave/leave_test.go", stableTest)
	want := filepath.FromSlash(`catch/catch_test.go:6:2: flakemask: loop retries until a call succeeds
catch/catch_test.go:13:3: flakemask: Skip is keyed on an error
`)
	code, stdout, stderr := runFlakemask(t, "./...")
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("flakemask ./... = exit %d, stdout %q, stderr %q; want exit 0, stdout %q, and empty stderr", code, stdout, stderr, want)
	}
}

func TestFlakemaskCheckerContract(t *testing.T) {
	flakemaskModule(t)
	writeFlakemaskFile(t, "catch/catch_test.go", retryTest)
	writeFlakemaskFile(t, "leave/leave_test.go", stableTest)
	porttest.CheckerContract(t, func() porttest.CheckerCase {
		return porttest.CheckerCase{
			Checker: flakemaskChecker(t),
			Clean:   "./leave",
			Dirty:   "./catch",
			Broken:  "./missing",
		}
	})
}

type flakemaskFailure struct{ *port.Failed }

func TestFlakemaskClassifiesCheckerFailures(t *testing.T) {
	classify := flakemaskClassifier(t)
	for _, tc := range []struct {
		failure error
		code    int
		rule    string
	}{
		{&port.Failed{Reason: "invalid source"}, cli.CodeEnvironment, "flakemask.check-failed"},
		{&port.Cancelled{}, cli.CodeInterrupted, "interrupted"},
		{flakemaskFailure{&port.Failed{Reason: "unexpected"}}, cli.CodeInternal, "internal"},
	} {
		problems, ok := classify(tc.failure)
		if !ok || len(problems) != 1 || problems[0].Code != tc.code || problems[0].Rule != tc.rule {
			t.Errorf("Classify(%T) = %v, %v; want one problem with code %d and rule %q", tc.failure, problems, ok, tc.code, tc.rule)
		}
	}
}

func TestFlakemaskClassifyDeclinesUnrelatedErrors(t *testing.T) {
	classify := flakemaskClassifier(t)
	if problems, ok := classify(errors.New("unrelated")); ok || problems != nil {
		t.Errorf("Classify(unrelated) = %v, %v; want nil, false", problems, ok)
	}
}

func flakemaskClassifier(t *testing.T) cli.Classifier {
	t.Helper()
	field := reflect.ValueOf(commandLine{}).FieldByName("Flakemask")
	if !field.IsValid() {
		t.Fatal("the flakemask command must register a classifier")
	}
	return field.Interface().(interface {
		Classify(error) ([]*cli.Problem, bool)
	}).Classify
}

func flakemaskModule(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	writeFlakemaskFile(t, "go.mod", "module example.test/flakemask\n\ngo 1.27\n")
}

func writeFlakemaskFile(t *testing.T, path, source string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runFlakemask(t *testing.T, patterns ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(t.Context(), append([]string{"flakemask"}, patterns...), &stdout, &stderr, diskAdapters())
	return code, stdout.String(), stderr.String()
}

func flakemaskChecker(t *testing.T) port.Checker {
	t.Helper()
	field := reflect.ValueOf(diskAdapters()).FieldByName("Flakemask")
	if !field.IsValid() {
		t.Fatal("the flakemask command must bind a checker")
	}
	return field.Interface().(port.Checker)
}
