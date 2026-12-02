package projectcontract

import (
	"strings"
	"testing"
)

const noticesFile = ".anti-slop/notices.sh"

func checkNoticesFollowTheGoMod(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	with := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil})
	if failure := initRoles(t, with); failure != nil {
		t.Fatal(failure)
	}
	files := with.snapshot().files
	if !strings.Contains(files[noticesFile], "go-licenses") || !strings.Contains(files["mise.toml"], "[tasks.notices]") {
		t.Errorf("a project with a go.mod got the script %q and the manifest %q", files[noticesFile], files["mise.toml"])
	}
	without := open(t, map[string][]byte{"a/a.go": nil})
	if failure := initRoles(t, without); failure != nil {
		t.Fatal(failure)
	}
	files = without.snapshot().files
	if _, present := files[noticesFile]; present || strings.Contains(files["mise.toml"], "go-licenses") {
		t.Errorf("a project without a go.mod got the licence notices: %q", files["mise.toml"])
	}
}
