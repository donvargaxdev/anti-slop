package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func clockpollChecker(t *testing.T) port.Checker {
	t.Helper()
	return analyzerChecker(t, "clockpoll")
}

func TestClockpollFixtures(t *testing.T) {
	t.Chdir("../..")
	const base = "internal/rules/clockpoll/testdata/src/"
	for _, tc := range []struct {
		fixture string
		want    string
	}{
		{"catch", base + "catch/catch_test.go:12:2: clockpoll: loop condition polls the wall clock with time.Now\n" +
			base + "catch/catch_test.go:19:2: clockpoll: loop condition polls the wall clock with time.Since\n" +
			base + "catch/catch_test.go:26:2: clockpoll: loop condition polls the wall clock with time.Until\n" +
			base + "catch/catch_test.go:31:2: clockpoll: loop waits on a time.After deadline\n" +
			base + "catch/catch_test.go:42:2: clockpoll: loop waits on a time.After deadline\n" +
			base + "catch/catch_test.go:54:3: clockpoll: loop waits on a time.After deadline\n" +
			base + "catch/catch_test.go:66:2: clockpoll: loop waits on a time.After deadline\n" +
			base + "catch/catch_test.go:76:2: clockpoll: loop waits on a time.After deadline\n" +
			base + "catch/catch_test.go:86:2: clockpoll: loop waits on a time.After deadline\n" +
			base + "catch/catch_test.go:96:2: clockpoll: loop waits on a time.After deadline\n"},
		{"leave", ""},
	} {
		var stdout, stderr bytes.Buffer
		code := run(t.Context(), []string{"clockpoll", "./" + base + tc.fixture + "/..."}, &stdout, &stderr, diskAdapters())
		got := filepath.ToSlash(stdout.String())
		if code != 0 || got != tc.want || stderr.String() != "" {
			t.Errorf("clockpoll %s = exit %d, stdout %q, stderr %q; want exit 0, stdout %q and empty stderr", tc.fixture, code, got, stderr.String(), tc.want)
		}
	}
}

func TestClockpollRefusesWhatItCannotCheck(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		pattern string
		code    int
	}{
		{"name=p", 80},
		{"./missing", 82},
	} {
		var stdout, stderr bytes.Buffer
		code := run(t.Context(), []string{"clockpoll", tc.pattern}, &stdout, &stderr, diskAdapters())
		if code != tc.code || stdout.Len() != 0 || !strings.Contains(stderr.String(), "anti-slop:") {
			t.Errorf("clockpoll %s = exit %d, stdout %q, stderr %q; want exit %d, no stdout and a message", tc.pattern, code, stdout.String(), stderr.String(), tc.code)
		}
	}
}
