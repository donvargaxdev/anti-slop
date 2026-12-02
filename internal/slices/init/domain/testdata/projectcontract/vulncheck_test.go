package projectcontract

import (
	"strings"
	"testing"
)

const vulncheckFile = ".anti-slop/govulncheck.sh"

func checkVulncheckFollowsTheGoMod(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	with := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil})
	if failure := initRoles(t, with); failure != nil {
		t.Fatal(failure)
	}
	files := with.snapshot().files
	if !strings.Contains(files[vulncheckFile], "govulncheck") || !strings.Contains(files[".reviewdog.yml"], "govulncheck:") {
		t.Errorf("a project with a go.mod got the script %q and the runners %q", files[vulncheckFile], files[".reviewdog.yml"])
	}
	without := open(t, map[string][]byte{"a/a.go": nil})
	if failure := initRoles(t, without); failure != nil {
		t.Fatal(failure)
	}
	files = without.snapshot().files
	if _, present := files[vulncheckFile]; present || strings.Contains(files[".reviewdog.yml"], "govulncheck") {
		t.Errorf("a project without a go.mod got the vulnerability check: %q", files[".reviewdog.yml"])
	}
}
