package projectcontract

import (
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/domain"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/project"
)

// initialized runs init over files with the real generated configuration and
// returns the project the run left.
func initialized(t *testing.T, files []string, goMod bool, roles ...string) *porttest.Project {
	t.Helper()
	project := &porttest.Project{Files: map[string][]byte{}, Render: project.ConfigurationWithoutNPMLock}
	for _, name := range files {
		project.Files[name] = []byte("package x\n")
	}
	if goMod {
		project.Files["go.mod"] = []byte("module example.invalid/m\n")
	}
	if _, failure := domain.Run(t.Context(), project, domain.Request{Roles: roles}); failure != nil {
		t.Fatalf("Run = %v", failure)
	}
	return project
}

var shopFiles = []string{
	"app/main.go", "internal/billing/b.go", "internal/billing/ledger/l.go",
	"internal/domain/d.go", "internal/shipping/s.go", "tools/gen/g.go",
}

func shopRoleFlags() []string {
	return []string{
		"entry=app", "core=internal/domain",
		"features:shipping=internal/shipping", "features:billing=internal/billing/**",
	}
}

func TestRunScopesImportsToTheirOwner(t *testing.T) {
	const want = `# Written by anti-slop init from the roles in anti-slop.yaml. Edit them there.
version: 3
workdir: .
exclude:
  - ".anti-slop"
  - "third_party/licenses"
components:
  "feature-shipping":
    in:
      - "internal/shipping"
  "feature-billing":
    in:
      - "internal/billing"
      - "internal/billing/ledger"
  "core":
    in:
      - "internal/domain"
  "unassigned":
    in:
      - "tools/gen"
  "entry":
    in:
      - "app"
deps:
  "feature-shipping":
    anyVendorDeps: true
    mayDependOn:
      - "feature-shipping"
      - "core"
      - "unassigned"
  "feature-billing":
    anyVendorDeps: true
    mayDependOn:
      - "feature-billing"
      - "core"
      - "unassigned"
  "core":
    mayDependOn:
      - "core"
  "unassigned":
    anyVendorDeps: true
    anyProjectDeps: true
  "entry":
    anyVendorDeps: true
    anyProjectDeps: true
`
	p := initialized(t, shopFiles, true, shopRoleFlags()...)
	if got := string(p.Files[policyFile]); got != want {
		t.Errorf("policy =\n%s\nwant\n%s", got, want)
	}
}

func TestRunNamesNoDirectoryByItsName(t *testing.T) {
	files := []string{"internal/domain/d.go", "internal/adapters/a.go"}
	p := initialized(t, files, true, "adapters=internal/domain")
	policy := string(p.Files[policyFile])
	for _, want := range []string{
		`"adapters":` + "\n    in:\n      - \"internal/domain\"\n",
		`"unassigned":` + "\n    in:\n      - \"internal/adapters\"\n",
	} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy lacks %q:\n%s", want, policy)
		}
	}
	if strings.Contains(policy, `"core"`) {
		t.Errorf("policy took a role from a directory's name:\n%s", policy)
	}
}

func TestRunKeepsAnEntryPackageInEntryWhateverFeatureOwnsIt(t *testing.T) {
	p := initialized(t, []string{"cmd/c.go", "cmd/billing/b.go"}, true, "entry=cmd/**", "features:billing=cmd/billing")
	policy := string(p.Files[policyFile])
	if want := "\"entry\":\n    in:\n      - \"cmd\"\n      - \"cmd/billing\"\n"; !strings.Contains(policy, want) {
		t.Errorf("policy lacks %q:\n%s", want, policy)
	}
	if strings.Contains(policy, "feature-billing") {
		t.Errorf("a feature took a package of the entry role:\n%s", policy)
	}
}

func TestRunGivesAFeatureAdapterItsOwner(t *testing.T) {
	files := []string{"internal/billing/command/c.go", "internal/billing/db/d.go", "internal/engine/e/domain/d.go"}
	p := initialized(t, files, true,
		"core=internal/engine/*/domain/**", "features=internal/billing/command/**",
		"adapters=internal/billing/**", "features:billing=internal/billing/**")
	policy := string(p.Files[policyFile])
	for _, want := range []string{
		"\"feature-billing\":\n    in:\n      - \"internal/billing/command\"\n",
		"\"adapters-billing\":\n    in:\n      - \"internal/billing/db\"\n",
		"\"adapters-billing\":\n    anyVendorDeps: true\n    mayDependOn:\n      - \"adapters-billing\"\n      - \"feature-billing\"\n      - \"core\"\n",
	} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy lacks %q:\n%s", want, policy)
		}
	}
}

func TestRunLeavesOutDirectoriesThatAreNotNamesOfPackages(t *testing.T) {
	for _, dir := range []string{"a*", "a?", "a[b", "a]b", "a{b", "a}b"} {
		p := initialized(t, []string{"x/x.go", dir + "/y.go"}, true, "core=**")
		policy := string(p.Files[policyFile])
		if !strings.Contains(policy, "- \"x\"\n") || strings.Contains(policy, dir) {
			t.Errorf("policy with directory %q:\n%s", dir, policy)
		}
	}
}

func TestRunQuotesWhatYAMLWouldRead(t *testing.T) {
	p := initialized(t, []string{"x: y/a.go", "#z/a.go", "q\"r/a.go"}, true, "core=**")
	policy := string(p.Files[policyFile])
	for _, want := range []string{`- "x: y"`, `- "#z"`, `- "q\"r"`} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy lacks %s:\n%s", want, policy)
		}
	}
}

func TestRunWritesNoPolicyUntilARoleNamesAPackage(t *testing.T) {
	for name, roles := range map[string][]string{
		"no role":                  nil,
		"a role naming no package": {"core=nothing"},
		"a slice naming none":      {"features:b=b"},
	} {
		p := initialized(t, []string{"a/a.go"}, true, roles...)
		if _, ok := p.Files[policyFile]; ok {
			t.Errorf("%s: init wrote a policy", name)
		}
		if !strings.Contains(string(p.Files[".reviewdog.yml"]), "go-arch-lint check") {
			t.Errorf("%s: the runner is missing", name)
		}
	}
}

func TestRunGivesAGoModuleItsToolsAndOnlyThen(t *testing.T) {
	for _, tc := range []struct {
		name  string
		goMod bool
		want  bool
	}{{"with a go.mod", true, true}, {"without a go.mod", false, false}} {
		p := initialized(t, []string{"a/a.go"}, tc.goMod, "features:a=a")
		got := map[string]bool{
			"runner":       strings.Contains(string(p.Files[".reviewdog.yml"]), "go-arch-lint"),
			"pin":          strings.Contains(string(p.Files["mise.toml"]), `"github:fe3dback/go-arch-lint" = "1.19.2"`),
			"lock":         strings.Contains(string(p.Files["mise.lock"]), `[tools."github:fe3dback/go-arch-lint"]`),
			"checksum":     strings.Contains(string(p.Files["mise.lock"]), "sha256:09bbdb8f2e8a578806e20e1dd28dba04b47026e21ae520cdb3157f95d9b2e23b"),
			"policy":       p.Files[policyFile] != nil,
			"rule":         p.Files[".anti-slop/go/suppressions/suppressions.go"] != nil,
			"registration": strings.Contains(string(p.Files[".anti-slop/go/plugin.go"]), "suppressions.Analyzer,\n"),
			"import":       strings.Contains(string(p.Files[".anti-slop/go/plugin.go"]), "anti-slop-lint/suppressions\"\n"),
		}
		for what, has := range got {
			if has != tc.want {
				t.Errorf("%s: %s = %v, want %v", tc.name, what, has, tc.want)
			}
		}
		for _, marker := range []string{"layers", "suppressions"} {
			if !tc.want && strings.Contains(string(p.Files[".anti-slop/go/plugin.go"]), marker) {
				t.Errorf("%s: the plugin names %s", tc.name, marker)
			}
		}
		if strings.Contains(string(p.Files[".anti-slop/go/plugin.go"]), "// layers") {
			t.Errorf("%s: a marker leaked into the plugin", tc.name)
		}
	}
}

func TestRunPlugsEveryOtherAnalyzerInWithAndWithoutTheRules(t *testing.T) {
	for _, goMod := range []bool{true, false} {
		p := initialized(t, []string{"a/a.go"}, goMod)
		plugin := string(p.Files[".anti-slop/go/plugin.go"])
		for _, want := range []string{"clockpoll.Analyzer,", "comments.Analyzer,", "conditions.Analyzer,", "funclen.Analyzer,", "recursion.Analyzer,", "unitslast.Analyzer,"} {
			if !strings.Contains(plugin, want) {
				t.Errorf("go.mod %v: plugin lacks %s", goMod, want)
			}
		}
	}
}
