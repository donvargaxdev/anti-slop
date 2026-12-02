package flakemask

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportsFlakeMasking(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		file    string
		want    string
	}{
		{"catch", "catch_test.go",
			"11:2: flakemask: loop retries until a call succeeds\n" +
				"19:2: flakemask: loop retries until a call succeeds\n" +
				"28:2: flakemask: loop retries until a call succeeds\n" +
				"37:2: flakemask: loop retries until a call succeeds\n" +
				"49:3: flakemask: Skip is keyed on an error\n" +
				"58:3: flakemask: Skip is keyed on an error\n" +
				"66:4: flakemask: Skip is keyed on an error\n" +
				"73:3: flakemask: Skip is keyed on an error\n"},
		{"leave", "", ""},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), "go", "run", "./cmd/anti-slop", "flakemask",
				"./internal/rules/flakemask/testdata/src/"+tc.fixture+"/...")
			cmd.Dir = "../../.."
			got, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("flakemask %s = %v, want exit 0\n%s", tc.fixture, err, got)
			}
			path := filepath.Join("internal", "rules", "flakemask", "testdata", "src", tc.fixture, tc.file)
			var want strings.Builder
			for line := range strings.Lines(tc.want) {
				want.WriteString(path + ":" + line)
			}
			if string(got) != want.String() {
				t.Errorf("flakemask %s output:\n%s\nwant:\n%s", tc.fixture, got, want.String())
			}
		})
	}
}
