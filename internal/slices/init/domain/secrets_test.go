package domain

import (
	"slices"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
)

// secretScan is the command every project registers before a commit.
const secretScan = "mise exec -- gitleaks git --staged --redact --verbose --no-banner --no-color"

func TestRunAddsTheSecretScanToThePreCommitHookOfEveryProject(t *testing.T) {
	withGoMod := goProject(nil)
	withoutGoMod := goProject(nil)
	delete(withoutGoMod.Files, "go.mod")
	for name, tc := range map[string]struct {
		files  *porttest.Project
		commit []string
	}{
		"a Go module": {withGoMod, []string{port.GoFormatCommand, secretScan}},
		"no go.mod":   {withoutGoMod, []string{secretScan}},
	} {
		if _, failure := Run(t.Context(), tc.files, Request{}); failure != nil {
			t.Fatalf("%s: %v", name, failure)
		}
		hooks := tc.files.Stacks.Hooks
		if hooks == nil || !slices.Equal(hooks.PreCommit, tc.commit) {
			t.Errorf("%s: the pre-commit commands are %v, want %v", name, hooks, tc.commit)
		}
		if hooks != nil && slices.Contains(hooks.PrePush, secretScan) {
			t.Errorf("%s: the secret scan runs at push", name)
		}
	}
}
