package domain

import (
	"reflect"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
)

// goModule reads the GoModule field of stacks by name, so the test builds before the field
// exists and fails, naming it, until it does.
func goModule(t *testing.T, stacks port.Stacks) bool {
	t.Helper()
	field := reflect.ValueOf(stacks).FieldByName("GoModule")
	if !field.IsValid() {
		t.Fatal("port.Stacks has no GoModule field for the Go hook commands")
	}
	return field.Bool()
}

// The commands of the hooks are the checks', added by the project adapter: init asks every
// project for the hooks and says whether the project is a Go module, and names no command.
func TestRunAsksForTheHooksOfEveryProjectAndNamesNoCommand(t *testing.T) {
	withGoMod := goProject(nil)
	withoutGoMod := goProject(nil)
	delete(withoutGoMod.Files, "go.mod")
	for name, tc := range map[string]struct {
		files    *porttest.Project
		goModule bool
	}{
		"a Go module": {withGoMod, true},
		"no go.mod":   {withoutGoMod, false},
	} {
		if _, failure := Run(t.Context(), tc.files, Request{}); failure != nil {
			t.Fatalf("%s: %v", name, failure)
		}
		stacks := tc.files.Stacks
		if stacks.Hooks == nil {
			t.Errorf("%s: the project is not asked for the hooks", name)
		} else if len(stacks.Hooks.PreCommit)+len(stacks.Hooks.PrePush) != 0 {
			t.Errorf("%s: init names the commands %v", name, *stacks.Hooks)
		}
		if got := goModule(t, stacks); got != tc.goModule {
			t.Errorf("%s: GoModule is %v, want %v", name, got, tc.goModule)
		}
	}
}

func TestInitializeSaysWhetherTheProjectIsAGoModule(t *testing.T) {
	withGoMod := goProject(nil)
	withoutGoMod := goProject(nil)
	delete(withoutGoMod.Files, "go.mod")
	for name, tc := range map[string]struct {
		files    *porttest.Project
		goModule bool
	}{
		"a Go module": {withGoMod, true},
		"no go.mod":   {withoutGoMod, false},
	} {
		if failure := Initialize(t.Context(), tc.files); failure != nil {
			t.Fatalf("%s: %v", name, failure)
		}
		if got := goModule(t, tc.files.Stacks); got != tc.goModule {
			t.Errorf("%s: GoModule is %v, want %v", name, got, tc.goModule)
		}
		if tc.files.Stacks.Hooks == nil {
			t.Errorf("%s: the project is not asked for the hooks", name)
		}
	}
}
