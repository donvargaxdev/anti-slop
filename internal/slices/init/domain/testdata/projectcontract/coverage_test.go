package projectcontract

import (
	"strings"
	"testing"
)

const (
	floorFile    = ".anti-slop/coverage-floors.txt"
	coverageFile = ".testcoverage.yml"
)

func checkFloorsFollowRoles(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil, "b/b.go": nil})
	run := func(roles ...string) string {
		t.Helper()
		if failure := initRoles(t, p, roles...); failure != nil {
			t.Fatal(failure)
		}
		return p.snapshot().files[floorFile]
	}
	if got := run(); got != "" {
		t.Errorf("no roles wrote the floors %q", got)
	}
	first := run("slices:a=a")
	if first != policyHeader+"^a$\n" {
		t.Fatalf("the floors are %q, want init's header and the pattern of a", first)
	}
	if again := run("slices:a=a"); again != first {
		t.Errorf("the same roles rewrote the floors as %q", again)
	}
	if second := run("slices:a=b"); second != policyHeader+"^b$\n" {
		t.Errorf("new roles left the floors as %q", second)
	}
	if got := run("slices:a=nothing"); !strings.HasPrefix(got, policyHeader) {
		t.Errorf("a role that names no package left the floors as %q", got)
	}
}

func checkForeignFloors(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	const owned = "^a$\n"
	p := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil, floorFile: []byte(owned)})
	before := p.snapshot()
	assertConfigurationFailure(t, initRoles(t, p, "slices:a=a"), floorFile+" already exists")
	assertSnapshot(t, p, before)
}

func checkFloorsOfAProjectWithoutAGoMod(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"a/a.go": nil})
	if failure := initRoles(t, p, "cmd=a"); failure != nil {
		t.Fatal(failure)
	}
	for _, name := range []string{floorFile, coverageFile, ".anti-slop/coverage.sh"} {
		if _, present := p.snapshot().files[name]; present {
			t.Errorf("a project without a go.mod got %s", name)
		}
	}
}

func checkCoverageConfigOfAnInitRun(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil, "b/b.go": nil})
	if failure := initRoles(t, p, "slices:a=a"); failure != nil {
		t.Fatal(failure)
	}
	first := p.snapshot().files[coverageFile]
	if !strings.Contains(first, "path: ^a$ # anti-slop init: slice-a") {
		t.Fatalf("the coverage configuration is %q, want the floor of a", first)
	}
	if failure := initRoles(t, p, "slices:a=b"); failure != nil {
		t.Fatal(failure)
	}
	if moved := p.snapshot().files[coverageFile]; !strings.Contains(moved, "path: ^b$ # anti-slop init: slice-a") || strings.Contains(moved, "^a$") {
		t.Errorf("new roles left the coverage configuration as\n%s", moved)
	}
}
