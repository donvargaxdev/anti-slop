package domain_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/domain"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// itosContainerFlags is the declaration of itos-container's layout, the one the
// docs give for Go: engines hold core and adapters, slices hold features and the
// adapters a feature owns, and entry is cmd.
var itosContainerFlags = []string{
	"core=internal/engine/*/domain/**,internal/engine/*/port/**",
	"features=internal/slices/*/command/**,internal/slices/*/domain/**,internal/slices/*/port/**",
	"adapters=internal/engine/**,internal/slices/**",
	"entry=cmd/**",
	"features:doctor=internal/slices/doctor/**",
	"features:run=internal/slices/run/**",
}

var itosContainerDirs = []string{
	"cmd/itos-container",
	"internal/engine/readiness/disk",
	"internal/engine/readiness/docker",
	"internal/engine/readiness/domain",
	"internal/engine/readiness/port",
	"internal/engine/readiness/port/porttest",
	"internal/slices/doctor/command",
	"internal/slices/doctor/inspection",
	"internal/slices/run/command",
}

// itosContainer is the configuration the flags above declare, with the core
// imports and core test imports the project names.
func itosContainer(t *testing.T) port.Config {
	t.Helper()
	declared, problems := domain.ParseFlags(itosContainerFlags)
	if len(problems) > 0 {
		t.Fatalf("the itos-container declaration was refused: %v", problems)
	}
	c := domain.Merge(port.Config{}, "example.invalid/itos-container", declared)
	if problems := domain.Validate(c); len(problems) > 0 {
		t.Fatalf("the itos-container configuration is invalid: %v", problems)
	}
	return c
}

// allowed is whether the policy lets the package from import the package to.
func allowed(t *testing.T, c port.Config, layers port.Layers, from, to string) bool {
	t.Helper()
	component := func(dir string) (port.Component, bool) {
		for _, candidate := range layers.Components {
			if slices.Contains(candidate.Dirs, dir) {
				return candidate, true
			}
		}
		return port.Component{}, false
	}
	importer, ok := component(from)
	if !ok {
		t.Fatalf("no component holds %s", from)
	}
	imported, ok := component(to)
	if !ok {
		t.Fatalf("no component holds %s", to)
	}
	return importer.Any || importer.Name == imported.Name || slices.Contains(importer.MayImport, imported.Name)
}

func TestItosContainerImportsAreAllowedOrReported(t *testing.T) {
	c := itosContainer(t)
	layers := domain.Layering(c, itosContainerDirs)
	for _, tc := range []struct {
		name     string
		from, to string
		want     bool
	}{
		{"rule 1: a feature imports core's port", "internal/slices/doctor/command", "internal/engine/readiness/port", true},
		{"rule 4: an adapter a feature owns imports core", "internal/slices/doctor/inspection", "internal/engine/readiness/domain", true},
		{"rule 4: an adapter imports the feature that owns it", "internal/slices/doctor/inspection", "internal/slices/doctor/command", true},
		{"rule 1: a feature imports an adapter of the engine", "internal/slices/doctor/command", "internal/engine/readiness/disk", false},
		{"rule 1: a feature imports the adapter it owns", "internal/slices/doctor/command", "internal/slices/doctor/inspection", false},
		{"rule 2: core imports an adapter", "internal/engine/readiness/domain", "internal/engine/readiness/disk", false},
		{"rule 2: core's port imports core's domain", "internal/engine/readiness/port", "internal/engine/readiness/domain", true},
		{"rule 2: core's port test helpers import its port", "internal/engine/readiness/port/porttest", "internal/engine/readiness/port", true},
		{"rule 2: core imports a feature", "internal/engine/readiness/domain", "internal/slices/doctor/command", false},
		{"rule 3: a feature imports another feature", "internal/slices/doctor/command", "internal/slices/run/command", false},
		{"rule 3: an adapter imports another feature", "internal/slices/doctor/inspection", "internal/slices/run/command", false},
		{"rule 4: an adapter imports another adapter", "internal/engine/readiness/disk", "internal/slices/doctor/inspection", false},
		{"rule 4: an adapter imports an adapter of its own role", "internal/engine/readiness/disk", "internal/engine/readiness/docker", true},
		{"rule 4: entry imports an engine adapter", "cmd/itos-container", "internal/engine/readiness/disk", true},
		{"rule 4: entry imports a feature's adapter", "cmd/itos-container", "internal/slices/doctor/inspection", true},
	} {
		if got := allowed(t, c, layers, tc.from, tc.to); got != tc.want {
			t.Errorf("%s: allowed = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestItosContainerComponents(t *testing.T) {
	layers := domain.Layering(itosContainer(t), itosContainerDirs)
	got := map[string][]string{}
	var order []string
	for _, component := range layers.Components {
		got[component.Name] = component.Dirs
		order = append(order, component.Name)
	}
	if want := "feature-doctor feature-run adapters-doctor core adapters entry"; strings.Join(order, " ") != want {
		t.Errorf("components = %v, want %s", order, want)
	}
	want := map[string][]string{
		"feature-doctor":  {"internal/slices/doctor/command"},
		"adapters-doctor": {"internal/slices/doctor/inspection"},
		"core":            {"internal/engine/readiness/domain", "internal/engine/readiness/port", "internal/engine/readiness/port/porttest"},
		"adapters":        {"internal/engine/readiness/disk", "internal/engine/readiness/docker"},
		"entry":           {"cmd/itos-container"},
	}
	for name, dirs := range want {
		if !slices.Equal(got[name], dirs) {
			t.Errorf("%s holds %v, want %v", name, got[name], dirs)
		}
	}
}

func TestUndeclaredRolesHaveNoLayers(t *testing.T) {
	if layers := domain.Layering(port.Config{Version: port.Version}, itosContainerDirs); len(layers.Components) != 0 {
		t.Errorf("Layering without roles = %+v, want none", layers)
	}
	c := port.Config{Version: port.Version, Go: port.Go{Roles: []port.Role{{Name: "core", Paths: []string{"nothing/**"}}}}}
	if layers := domain.Layering(c, itosContainerDirs); len(layers.Components) != 0 {
		t.Errorf("Layering of roles that name no package = %+v, want none", layers)
	}
	// Once a role names a package, the same configuration does have a layer.
	c.Go.Roles[0].Paths = []string{"internal/engine/*/domain"}
	layers := domain.Layering(c, itosContainerDirs)
	if len(layers.Components) == 0 || layers.Components[0].Name != "core" ||
		!slices.Equal(layers.Components[0].Dirs, []string{"internal/engine/readiness/domain"}) {
		t.Errorf("Layering of a core that names a package = %+v, want a core component first", layers)
	}
}

func TestUnassignedAndUnownedPackagesKeepTheirOwnRules(t *testing.T) {
	c := port.Config{Version: port.Version, Go: port.Go{
		Roles: []port.Role{
			{Name: "core", Paths: []string{"core"}}, {Name: "features", Paths: []string{"uc"}},
			{Name: "adapters", Paths: []string{"db"}}, {Name: "entry", Paths: []string{"app"}},
		},
		Slices: []port.Slice{{Name: "x", Paths: []string{"x"}}},
	}}
	dirs := []string{"app", "core", "db", "misc", "uc", "x"}
	layers := domain.Layering(c, dirs)
	for _, tc := range []struct {
		from, to string
		want     bool
	}{
		{"x", "core", true}, {"x", "uc", true}, {"x", "misc", true}, {"x", "db", false},
		{"uc", "core", true}, {"uc", "x", false}, {"uc", "db", false},
		{"db", "core", true}, {"db", "uc", false}, {"db", "x", false},
		{"misc", "core", true}, {"misc", "uc", true}, {"misc", "db", true}, {"misc", "x", true}, {"misc", "app", true},
		{"core", "misc", false}, {"core", "uc", false},
		{"app", "x", true}, {"app", "misc", true},
	} {
		if got := allowed(t, c, layers, tc.from, tc.to); got != tc.want {
			t.Errorf("%s imports %s: allowed = %v, want %v", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestFormerRoleNamesReadAsTheCurrentOnes(t *testing.T) {
	declared, problems := domain.ParseFlags([]string{"slices:a=a", "domain=d", "cmd=c"})
	if len(problems) > 0 || len(declared.Slices) != 1 || declared.Roles[0].Name != "core" || declared.Roles[1].Name != "entry" {
		t.Errorf("ParseFlags with the former names = %+v, %v", declared, problems)
	}
	old := port.Config{Version: port.Version, Go: port.Go{Roles: []port.Role{{Name: "domain", Paths: []string{"d"}}}}}
	merged := domain.Merge(old, "", port.Go{})
	if merged.Go.Roles[0].Name != "core" || domain.Equal(old, merged) {
		t.Errorf("Merge kept the former name or called the result equal: %+v", merged.Go.Roles)
	}
	if got := domain.Assign(old, "d"); got.Role != "core" {
		t.Errorf("Assign under a former name = %+v, want core", got)
	}
	twice := port.Config{Version: port.Version, Go: port.Go{Roles: []port.Role{{Name: "domain", Paths: []string{"d"}}, {Name: "core", Paths: []string{"e"}}}}}
	if problems := domain.Validate(twice); len(problems) != 1 || !strings.Contains(problems[0], "listed twice") {
		t.Errorf("Validate of a role under both names = %v, want it listed twice", problems)
	}
}

func TestFlagsRefuseTheWrongOwnerNames(t *testing.T) {
	_, problems := domain.ParseFlags([]string{"core:x=a", "adapters:y=b", "features:b/c=a", "layers=x", "slices:=a"})
	if len(problems) != 5 {
		t.Fatalf("problems = %v, want 5", problems)
	}
	for i, want := range []string{"only features takes a feature name", "only features takes a feature name", "is not a name of letters", `"layers" is not one of core, features, adapters, entry`, "is not a name of letters"} {
		if !strings.Contains(problems[i], want) {
			t.Errorf("problem %d = %q, want it to say %q", i, problems[i], want)
		}
	}
}

func TestEqualSeesAFeatureChange(t *testing.T) {
	base := itosContainer(t)
	same := itosContainer(t)
	if !domain.Equal(base, same) {
		t.Fatal("two reads of the same declaration are not Equal")
	}
	for name, change := range map[string]func(c *port.Config){
		"feature": func(c *port.Config) { c.Go.Slices = c.Go.Slices[:1] },
	} {
		other := itosContainer(t)
		change(&other)
		if domain.Equal(base, other) {
			t.Errorf("Equal after changing the %s = true, want false", name)
		}
	}
}
