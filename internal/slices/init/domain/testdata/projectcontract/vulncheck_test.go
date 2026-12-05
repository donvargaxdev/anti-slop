package projectcontract

import (
	"strings"
	"testing"
)

func checkVulncheckFollowsTheGoMod(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	with := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil})
	if failure := initRoles(t, with); failure != nil {
		t.Fatal(failure)
	}
	files := with.snapshot().files
	if !strings.Contains(files[".reviewdog.yml"], "govulncheck:") {
		t.Errorf("a project with a go.mod got the runners %q", files[".reviewdog.yml"])
	}
	without := open(t, map[string][]byte{"a/a.go": nil})
	if failure := initRoles(t, without); failure != nil {
		t.Fatal(failure)
	}
	files = without.snapshot().files
	if strings.Contains(files[".reviewdog.yml"], "govulncheck") {
		t.Errorf("a project without a go.mod got the vulnerability check: %q", files[".reviewdog.yml"])
	}
}

func checkCoverageFollowsTheGoMod(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	with := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil})
	if failure := initRoles(t, with); failure != nil {
		t.Fatal(failure)
	}
	if manifest := with.snapshot().files["mise.toml"]; !strings.Contains(manifest, "run = \"itos-cc coverage floors\"\n") {
		t.Errorf("a project with a go.mod got the manifest %q", manifest)
	}
	without := open(t, map[string][]byte{"a/a.go": nil})
	if failure := initRoles(t, without); failure != nil {
		t.Fatal(failure)
	}
	if manifest := without.snapshot().files["mise.toml"]; strings.Contains(manifest, "coverage") {
		t.Errorf("a project without a go.mod got the coverage task: %q", manifest)
	}
}
