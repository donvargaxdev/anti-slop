package clockpoll_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportsPollingLoopsInTestFiles(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		want    string
	}{
		{"catch",
			"12:2: clockpoll: loop condition polls the wall clock with time.Now\n" +
				"19:2: clockpoll: loop condition polls the wall clock with time.Since\n" +
				"26:2: clockpoll: loop condition polls the wall clock with time.Until\n" +
				"31:2: clockpoll: loop waits on a time.After deadline\n" +
				"42:2: clockpoll: loop waits on a time.After deadline\n" +
				"54:3: clockpoll: loop waits on a time.After deadline\n" +
				"66:2: clockpoll: loop waits on a time.After deadline\n" +
				"76:2: clockpoll: loop waits on a time.After deadline\n" +
				"86:2: clockpoll: loop waits on a time.After deadline\n" +
				"96:2: clockpoll: loop waits on a time.After deadline\n"},
		{"leave", ""},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), "go", "run", "./cmd/anti-slop", "clockpoll",
				"./internal/rules/clockpoll/testdata/src/"+tc.fixture+"/...")
			cmd.Dir = "../../.."
			got, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("clockpoll %s = %v, want exit 0\n%s", tc.fixture, err, got)
			}
			path := filepath.Join("internal", "rules", "clockpoll", "testdata", "src", tc.fixture, tc.fixture+"_test.go")
			var want strings.Builder
			for line := range strings.Lines(tc.want) {
				want.WriteString(path + ":" + line)
			}
			if string(got) != want.String() {
				t.Errorf("clockpoll %s output:\n%s\nwant:\n%s", tc.fixture, got, want.String())
			}
		})
	}
}
