package project

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestChecksRegisterThemselves adds a stand-in check to the package from a file of its own,
// testdata/standin_check_test.go.txt, through the go tool's overlay, and runs the tests in that
// file: init configures the check, and no file of the package names it. The overlay keeps the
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
	for _, name := range []string{"TestStandInCheckIsConfigured", "TestStandInCheckAppliesOnlyWhereItsPlanSaysSo", "TestStandInChecksApplyInTheOrderOfTheirNames", "TestStandInRunnersKeepTheOrderInitHasAlwaysWritten"} {
		if !bytes.Contains(out.Bytes(), []byte("--- PASS: "+name)) {
			t.Errorf("%s did not run and pass:\n%s", name, out.String())
		}
	}
}
