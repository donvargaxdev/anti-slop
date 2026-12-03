package project

import (
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestConfigurationWritesNoScriptUnderAntiSlop(t *testing.T) {
	for name, stacks := range map[string]port.Stacks{
		"a Go module":       {Go: true, Notices: "example.invalid/m"},
		"a prose project":   {Prose: true},
		"a TypeScript only": {TypeScript: true},
	} {
		files := ConfigurationWithoutNPMLock(stacks)
		if _, ok := files[".anti-slop/pre-commit"]; ok {
			t.Errorf("%s: init writes .anti-slop/pre-commit, which nothing runs", name)
		}
	}
}
