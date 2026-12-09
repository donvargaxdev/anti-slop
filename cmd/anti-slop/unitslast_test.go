package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port"
	"github.com/donvargaxdev/anti-slop/internal/engine/checking/port/porttest"
)

func unitslastChecker(t *testing.T) port.Checker {
	t.Helper()
	return analyzerChecker(t, "unitslast")
}

const unitslastFixtures = "../../internal/rules/unitslast/testdata/src"

func TestUnitslastCheckerContract(t *testing.T) {
	checker := unitslastChecker(t)
	t.Chdir(unitslastFixtures)
	porttest.CheckerContract(t, func() porttest.CheckerCase {
		return porttest.CheckerCase{
			Checker: checker,
			Clean:   "./leave",
			Dirty:   "./catch",
			Broken:  "./missing",
		}
	})
}

func TestUnitslastCheckerRejectsAnEmptyPackageMatch(t *testing.T) {
	checker := unitslastChecker(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("go.mod", []byte("module example.test/empty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	found, failure := checker.Check(t.Context(), []string{"./..."})
	failed, ok := failure.(*port.Failed)
	if found != nil || !ok || failed.Reason != "the patterns match no package" {
		t.Errorf("Check(./...) = %v, %v, want no findings and a no-match failure", found, failure)
	}
}

func TestUnitslastCheckerKeepsAbsolutePathForFindingsOutsideItsDirectory(t *testing.T) {
	checker := unitslastChecker(t)
	name, err := filepath.Abs(filepath.Join(unitslastFixtures, "catch", "catch.go"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(unitslastFixtures, "leave"))
	found, failure := checker.Check(t.Context(), []string{name})
	if failure != nil || len(found) == 0 {
		t.Fatalf("Check(%q) = %v, %v, want findings and no failure", name, found, failure)
	}
	for _, finding := range found {
		if finding.Path != name {
			t.Errorf("finding path = %q, want %q", finding.Path, name)
		}
	}
}
