package domain_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/domain"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

func configWithSlice(name string, paths ...string) port.Config {
	return port.Config{Version: port.Version, Go: port.Go{
		Slices: []port.Slice{{Name: name, Paths: paths}},
	}}
}

func TestSliceNamesAcceptTheirWholeAlphabet(t *testing.T) {
	for _, name := range []string{"a", "z", "A", "Z", "0", "9", "a-b", "a_b", "x0"} {
		if problems := domain.Validate(configWithSlice(name, "x")); len(problems) > 0 {
			t.Errorf("Validate with slice %q = %v, want none", name, problems)
		}
	}
	for _, name := range []string{"", "a b", "a/b", "a.b", "/", ":", "@", "[", "`", "{"} {
		problems := domain.Validate(configWithSlice(name, "x"))
		if len(problems) != 1 || !strings.Contains(problems[0], "go.features[0].name") {
			t.Errorf("Validate with slice %q = %v, want one problem naming go.features[0].name", name, problems)
		}
	}
}

func TestEqualComparesNamesAndPathsOfRolesAndSlices(t *testing.T) {
	base := port.Config{Version: port.Version, Go: port.Go{
		Module: "m",
		Roles:  []port.Role{{Name: "domain", Paths: []string{"a"}}},
		Slices: []port.Slice{{Name: "s", Paths: []string{"b"}}},
	}}
	same := port.Config{Version: port.Version, Go: port.Go{
		Module: "m",
		Roles:  []port.Role{{Name: "domain", Paths: []string{"a"}}},
		Slices: []port.Slice{{Name: "s", Paths: []string{"b"}}},
	}}
	if !domain.Equal(base, same) {
		t.Fatalf("Equal of identical configurations = false")
	}
	tests := map[string]func(c *port.Config){
		"version":     func(c *port.Config) { c.Version++ },
		"module":      func(c *port.Config) { c.Go.Module = "n" },
		"role name":   func(c *port.Config) { c.Go.Roles[0].Name = "cmd" },
		"role paths":  func(c *port.Config) { c.Go.Roles[0].Paths = []string{"x"} },
		"slice name":  func(c *port.Config) { c.Go.Slices[0].Name = "t" },
		"slice paths": func(c *port.Config) { c.Go.Slices[0].Paths = []string{"x"} },
	}
	for name, change := range tests {
		other := port.Config{Version: same.Version, Go: port.Go{
			Module: same.Go.Module,
			Roles:  []port.Role{{Name: "domain", Paths: []string{"a"}}},
			Slices: []port.Slice{{Name: "s", Paths: []string{"b"}}},
		}}
		change(&other)
		if domain.Equal(base, other) {
			t.Errorf("Equal after changing the %s = true, want false", name)
		}
	}
}

func TestMatchRefusesAnInvalidGlob(t *testing.T) {
	if domain.Match("[", "[") {
		t.Errorf("Match of an invalid glob = true, want false")
	}
	if !domain.Match("core/**", "core/a/b") || domain.Match("core/*", "core/a/b") {
		t.Errorf("Match of ** and * did not follow the documented globs")
	}
}

func TestAssignGivesTheFirstListedRoleAndSlice(t *testing.T) {
	c := port.Config{Version: port.Version, Go: port.Go{
		Roles:  []port.Role{{Name: "domain", Paths: []string{"core"}}},
		Slices: []port.Slice{{Name: "billing", Paths: []string{"core", "pay/**"}}},
	}}
	if got := domain.Assign(c, "core"); got != (domain.Assignment{Role: "core", Slice: "billing"}) {
		t.Errorf("Assign(core) = %+v", got)
	}
	if got := domain.Assign(c, "pay/x"); got != (domain.Assignment{Role: "features", Slice: "billing"}) {
		t.Errorf("Assign(pay/x) = %+v", got)
	}
	if got := domain.Assign(c, "other"); got != (domain.Assignment{}) {
		t.Errorf("Assign(other) = %+v, want none", got)
	}
}

func TestParseFlagsAndMergeAndDeclared(t *testing.T) {
	declared, problems := domain.ParseFlags([]string{"cmd=cmd/**", "domain=a,b", "domain=b,c", "features:s=s/**"})
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if len(declared.Roles) != 2 || declared.Roles[0].Name != "core" || len(declared.Roles[0].Paths) != 3 || declared.Roles[1].Name != "entry" {
		t.Errorf("roles = %+v", declared.Roles)
	}
	if len(declared.Slices) != 1 || declared.Slices[0].Name != "s" {
		t.Errorf("features = %+v", declared.Slices)
	}
	if _, problems := domain.ParseFlags([]string{"nope", "x=a", "domain:y=a", "features:b/c=a", "cmd=["}); len(problems) != 5 {
		t.Errorf("problems = %v, want 5", problems)
	}
	base := port.Config{Version: port.Version, Go: port.Go{Module: "old", Roles: []port.Role{{Name: "entry", Paths: []string{"old"}}}}}
	merged := domain.Merge(base, "new", declared)
	if merged.Go.Module != "new" || len(merged.Go.Roles) != 2 || merged.Go.Roles[0].Paths[0] != "cmd/**" {
		t.Errorf("merged = %+v", merged)
	}
	if kept := domain.Merge(base, "", port.Go{}); kept.Version != base.Version || !reflect.DeepEqual(kept.Go, base.Go) {
		t.Errorf("Merge with nothing declared changed the base: %+v", kept)
	}
	if domain.Declared(base) == false || domain.Declared(port.Config{}) {
		t.Errorf("Declared is wrong")
	}
	if domain.Declared(configWithSlice("s", "x")) == false {
		t.Errorf("Declared ignores slices")
	}
}

func TestVersionMustBeReadable(t *testing.T) {
	if problems := domain.Validate(port.Config{Version: 9}); len(problems) != 1 {
		t.Errorf("Validate = %v", problems)
	}
	bad := port.Config{Version: port.Version, Go: port.Go{
		Roles:  []port.Role{{Name: "x", Paths: []string{"a"}}, {Name: "cmd", Paths: []string{"a"}}, {Name: "cmd"}},
		Slices: []port.Slice{{Name: "s", Paths: []string{"a"}}, {Name: "s", Paths: []string{"a"}}},
	}}
	if problems := domain.Validate(bad); len(problems) != 4 {
		t.Errorf("Validate = %v, want 4", problems)
	}
}
