package project

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// TestChecksRegisterThemselves adds a stand-in check to the package from a file of its own,
// testdata/standin_check_test.go.txt, through the go tool's overlay, and runs the tests in that
// file: init configures the check with every extension point a real check has (pins, files,
// runners, tasks, hook commands, docs), and no file of the package names it. The overlay keeps the
// stand-in out of every other test's run.
func TestChecksRegisterThemselves(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {
		filepath.Join(dir, "standin_check_test.go"): filepath.Join(dir, "testdata", "standin_check_test.go.txt"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	overlayFile := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(overlayFile, overlay, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v", "-overlay="+overlayFile, "-run", "^TestStandIn", ".")
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("the stand-in check's tests failed: %v\n%s", err, out.String())
	}
	for _, name := range []string{"TestStandInCheckIsConfigured", "TestStandInHooksAndDocsComeFromTheCheck", "TestStandInCheckAppliesOnlyWhereItsPlanSaysSo", "TestStandInChecksApplyInTheOrderOfTheirNames", "TestStandInRunnersKeepTheOrderInitHasAlwaysWritten"} {
		if !bytes.Contains(out.Bytes(), []byte("--- PASS: "+name)) {
			t.Errorf("%s did not run and pass:\n%s", name, out.String())
		}
	}
}

// TestEveryCheckHasItsFileInTheChecksDocs holds the registry and docs/init-checks to each
// other: each registered check names a file there that holds its lines for MAP.md, and each
// file there but the README belongs to a registered check. A check's docs are its own file,
// not a section of a file the other checks share.
func TestEveryCheckHasItsFileInTheChecksDocs(t *testing.T) {
	folder := filepath.Join("..", "..", "..", "..", "docs", "init-checks")
	named := make(map[string]bool)
	for _, doc := range docNames(t) {
		if doc == "" || doc == "README.md" || filepath.Base(doc) != doc {
			t.Errorf("a check names %q, which is not a file of its own in docs/init-checks", doc)
			continue
		}
		if named[doc] {
			t.Errorf("two checks name %s", doc)
		}
		named[doc] = true
		data, err := os.ReadFile(filepath.Join(folder, doc))
		if err != nil {
			t.Errorf("a check's file in docs/init-checks: %v", err)
			continue
		}
		for _, line := range []string{"- Start:", "- Test:"} {
			if !bytes.Contains(data, []byte("\n"+line)) {
				t.Errorf("%s has no %q line for MAP.md", doc, line)
			}
		}
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if name := entry.Name(); name != "README.md" && !named[name] {
			t.Errorf("docs/init-checks/%s belongs to no registered check", name)
		}
	}
}

// docNames are the files of docs/init-checks the registered checks name. It reads each check's
// doc field by name, so the test builds before the field exists and fails, naming it, until it does.
func docNames(t *testing.T) []string {
	t.Helper()
	var names []string
	for _, c := range registry {
		field := reflect.ValueOf(c).FieldByName("doc")
		if !field.IsValid() {
			t.Fatal("check has no doc field for its file in docs/init-checks")
		}
		names = append(names, field.String())
	}
	return names
}

// docs are the files of docs/init-checks the registered checks name, in the order of the
// checks' names. Only the tests read them, the stand-in's among them. It reads the fields by
// name, like docNames, and sorts the checks itself, so it needs nothing of the registry but
// its checks.
func docs() []string {
	type named struct{ name, doc string }
	var checks []named
	for _, c := range registry {
		v := reflect.ValueOf(c)
		checks = append(checks, named{v.FieldByName("name").String(), v.FieldByName("doc").String()})
	}
	sort.Slice(checks, func(i, j int) bool { return checks[i].name < checks[j].name })
	out := make([]string, 0, len(checks))
	for _, c := range checks {
		out = append(out, c.doc)
	}
	return out
}
