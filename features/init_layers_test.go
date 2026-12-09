package features

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	layerModule = "example.invalid/layers"
	archLint    = "1.19.2"
)

// The fixture is a module of two slices, billing and shipping, and a main
// package. Its base commit holds the permitted edges only: billing imports
// its own ledger and the main package imports billing.
var layerBase = map[string]string{
	"go.mod":                        "module " + layerModule + "\n\ngo 1.27\n",
	"app/main.go":                   "package main\n\nimport _ \"" + layerModule + "/internal/billing\"\n\nfunc main() {}\n",
	"internal/billing/billing.go":   "package billing\n\nimport _ \"" + layerModule + "/internal/billing/ledger\"\n",
	"internal/billing/ledger/l.go":  "package ledger\n",
	"internal/shipping/shipping.go": "package shipping\n",
}

// The change adds the forbidden edge from billing into shipping, and both
// comments that would silence a rule on it.
const layerChange = `package billing

import (
	_ "` + layerModule + `/internal/billing/ledger"
	_ "` + layerModule + `/internal/shipping" //nolint:depguard // the edge is needed
)

func blanket() {
	_ = 1 //nolint
}
`

var layerRoleFlags = []string{
	"--roles", "features:billing=internal/billing/**",
	"--roles", "features:shipping=internal/shipping",
	"--roles", "entry=app",
}

func TestInitGoLayerRules(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("declared roles write the owner-scoped rules", func(t *testing.T) {
		project, base := layerFixture(t, layerBase)
		result, code := initRoles(t, bin, project, layerRoleFlags...)
		if code != 0 || result.Roles == nil || !result.Roles.Declared {
			t.Fatalf("init exited %d with roles %+v, want 0 and declared", code, result.Roles)
		}
		policy := readProjectFile(t, project, ".anti-slop/go-arch-lint.yml")
		requireAll(t, ".anti-slop/go-arch-lint.yml", policy, `"feature-billing":`, `"feature-shipping":`,
			`- "internal/billing/ledger"`, `"entry":`, "anyProjectDeps: true")
		if got := section(policy, `  "feature-billing":`); strings.Contains(got, "feature-shipping") {
			t.Errorf("billing may import shipping in\n%s", got)
		}
		requireAll(t, ".reviewdog.yml", readProjectFile(t, project, ".reviewdog.yml"), "go-arch-lint check", "Component %m in %f:%l")
		requireAll(t, "mise.toml", readProjectFile(t, project, "mise.toml"), `"github:fe3dback/go-arch-lint" = "`+archLint+`"`)
		requireAll(t, "mise.lock", readProjectFile(t, project, "mise.lock"), "sha256:09bbdb8f2e8a578806e20e1dd28dba04b47026e21ae520cdb3157f95d9b2e23b")
		requireAll(t, "the plugin", readProjectFile(t, project, ".anti-slop/go/plugin.go"), "suppressions.Analyzer")
		commitChange(t, project, "internal/billing/billing.go", layerChange)
		out := lintRunner(t, project, base)
		requireAll(t, "the lint task", out, "internal/billing/billing.go:5:", "feature-billing shouldn't depend on "+layerModule+"/internal/shipping")
		if strings.Contains(out, "ledger") || strings.Contains(out, "app/main.go") {
			t.Errorf("the lint task named a permitted edge:\n%s", out)
		}
	})
	t.Run("both suppression forms are reported", func(t *testing.T) {
		project, _ := layerFixture(t, layerBase)
		commitChange(t, project, "internal/billing/billing.go", layerChange)
		run := runBinary(t, bin, project, "suppressions", "./...")
		requireAll(t, "suppressions", filepath.ToSlash(run.stdout),
			"internal/billing/billing.go:5:", "suppressions: //nolint:depguard suppresses the import rules",
			"internal/billing/billing.go:9:", "suppressions: a //nolint with no linter named suppresses every rule")
		if run.code != 0 || run.stderr != "" {
			t.Errorf("suppressions exited %d with stderr %q, want a quiet success", run.code, run.stderr)
		}
	})
	t.Run("undeclared roles stay report-only", func(t *testing.T) {
		project, base := layerFixture(t, layerBase)
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || result.Roles.Declared {
			t.Fatalf("init exited %d with roles %+v, want 0 and none declared", code, result.Roles)
		}
		for _, p := range result.Roles.Packages {
			if p.Role != "" || p.Slice != "" {
				t.Errorf("package %s was given role %q and slice %q without a declaration", p.Package, p.Role, p.Slice)
			}
		}
		requireNoFile(t, project, ".anti-slop/go-arch-lint.yml")
		requireAll(t, ".reviewdog.yml", readProjectFile(t, project, ".reviewdog.yml"), "No roles are declared in anti-slop.yaml")
		commitChange(t, project, "internal/billing/billing.go", layerChange)
		if out := lintRunner(t, project, base); strings.Contains(out, "[go-arch-lint]") {
			t.Errorf("the undeclared fixture reported an import:\n%s", out)
		}
	})
	t.Run("a project without a go.mod gets none of it", func(t *testing.T) {
		files := map[string]string{"main.go": "package main\n\nfunc main() {}\n", "internal/billing/b.go": "package billing\n"}
		project, _ := layerFixture(t, files)
		result, code := initRoles(t, bin, project, layerRoleFlags...)
		if code != 0 || result.Roles == nil || result.Roles.Imports {
			t.Fatalf("init exited %d with roles %+v, want 0 and no import rules", code, result.Roles)
		}
		requireNoFile(t, project, ".anti-slop/go-arch-lint.yml")
		requireNoFile(t, project, ".anti-slop/go/suppressions/suppressions.go")
		for _, name := range []string{".reviewdog.yml", "mise.toml", "mise.lock", ".anti-slop/go/plugin.go"} {
			if got := readProjectFile(t, project, name); strings.Contains(got, "go-arch-lint") || strings.Contains(got, "suppressions") {
				t.Errorf("%s names the import rules of a project without a go.mod:\n%s", name, got)
			}
		}
	})
	t.Run("a second init follows the roles and refuses a file it did not write", func(t *testing.T) {
		project, _ := layerFixture(t, layerBase)
		initRoles(t, bin, project, layerRoleFlags...)
		if _, code := initRoles(t, bin, project, "--roles", "features:billing=internal/billing"); code != 0 {
			t.Fatalf("second init exited %d, want 0", code)
		}
		policy := readProjectFile(t, project, ".anti-slop/go-arch-lint.yml")
		if strings.Contains(section(policy, `  "feature-billing":`), "ledger") || !strings.Contains(section(policy, `  "unassigned":`), "ledger") {
			t.Errorf("the second init kept the old policy:\n%s", policy)
		}
		writeProjectFile(t, project, ".anti-slop/go-arch-lint.yml", "version: 3\n")
		result, code := initRoles(t, bin, project)
		if code != 82 || len(result.Problems) != 1 || result.Problems[0].Rule != "init.configuration" {
			t.Errorf("init exited %d with %+v, want 82 and one init.configuration problem", code, result.Problems)
		}
		if got := readProjectFile(t, project, ".anti-slop/go-arch-lint.yml"); got != "version: 3\n" {
			t.Errorf("init replaced a file it did not write:\n%s", got)
		}
	})
}

func requireAll(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%s lacks %q:\n%s", what, want, got)
		}
	}
}

func requireNoFile(t *testing.T, project, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(name))); !os.IsNotExist(err) {
		t.Errorf("%s exists, or cannot be told not to: %v", name, err)
	}
}

// section is the indented block that starts at heading in a generated policy.
func section(policy, heading string) string {
	_, rest, _ := strings.Cut(policy, heading+"\n")
	var block []string
	for line := range strings.Lines(rest) {
		if strings.HasPrefix(line, "  \"") || !strings.HasPrefix(line, " ") {
			break
		}
		block = append(block, line)
	}
	return strings.Join(block, "")
}

// layerFixture is a Git project holding files in its first commit, made on
// main, and the name of that commit. The work goes on a branch after it.
func layerFixture(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	project := t.TempDir()
	for name, content := range files {
		writeProjectFile(t, project, name, content)
	}
	gitIn(t, project, "init", "-q", "-b", "main")
	gitIn(t, project, "add", ".")
	gitIn(t, project, "commit", "-q", "-m", "base")
	base := strings.TrimSpace(gitIn(t, project, "rev-parse", "HEAD"))
	gitIn(t, project, "switch", "-q", "-c", "change")
	return project, base
}

func commitChange(t *testing.T, project, name, content string) {
	t.Helper()
	writeProjectFile(t, project, name, content)
	gitIn(t, project, "add", name)
	gitIn(t, project, "commit", "-q", "-m", "change")
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=anti-slop features", "GIT_AUTHOR_EMAIL=features@localhost",
		"GIT_COMMITTER_NAME=anti-slop features", "GIT_COMMITTER_EMAIL=features@localhost")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// lintRunner runs the generated lint task's import check as the task does,
// through Reviewdog over the changes since base, and returns what it printed.
// It returns "" and skips the rest of the test when the pinned tools are not
// installed: mise install --locked puts them on the PATH.
func lintRunner(t *testing.T, project, base string) string {
	t.Helper()
	for _, tool := range []string{"reviewdog", "go-arch-lint"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on the PATH; mise install --locked provides the pinned tools", tool)
		}
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh is not on the PATH; the lint task needs a POSIX sh, which Git for Windows provides")
	}
	cmd := exec.CommandContext(t.Context(), "reviewdog", "-conf", ".reviewdog.yml", "-runners=go-arch-lint",
		"-diff=git diff "+base, "-reporter=local")
	cmd.Dir = project
	// On Windows reviewdog runs a runner with cmd.exe unless SHELL is set, so
	// set it to the sh on the PATH, as the lint task does.
	cmd.Env = append(os.Environ(), "SHELL="+sh)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("the lint task failed: %v\n%s", err, out)
	}
	return string(out)
}

func runBinary(t *testing.T, bin, project string, args ...string) textRun {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, args...)
	cmd.Dir = project
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run := textRun{}
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		run.code = exit.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
}

func TestInitGoLayerRulesRefuseWhereThePolicyCannotBeRead(t *testing.T) {
	bin := rolesBinary(t)
	for _, tc := range []struct {
		name  string
		block func(t *testing.T, project string)
	}{
		{"the policy is a directory", func(t *testing.T, project string) {
			if err := os.MkdirAll(filepath.Join(project, ".anti-slop", "go-arch-lint.yml"), 0o750); err != nil {
				t.Fatal(err)
			}
		}},
		{"the folder is a file", func(t *testing.T, project string) {
			writeProjectFile(t, project, ".anti-slop", "not a folder\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, _ := layerFixture(t, layerBase)
			tc.block(t, project)
			result, code := initRoles(t, bin, project, layerRoleFlags...)
			if code != 82 || len(result.Problems) != 1 || result.Problems[0].Rule != "init.configuration" {
				t.Errorf("init exited %d with %+v, want 82 and one init.configuration problem", code, result.Problems)
			}
			for _, name := range []string{"mise.toml", ".reviewdog.yml"} {
				requireNoFile(t, project, name)
			}
		})
	}
}

// Directories named like patterns hold Go files too. No import path is one, so
// the policy leaves them out and keeps the rest.
func TestInitGoLayerRulesSkipDirectoriesNamedLikePatterns(t *testing.T) {
	bin := rolesBinary(t)
	files := map[string]string{}
	maps.Copy(files, layerBase)
	files["internal/[odd]/o.go"] = "package odd\n"
	files["internal/{odd}/o.go"] = "package odd\n"
	project, _ := layerFixture(t, files)
	result, code := initRoles(t, bin, project, layerRoleFlags...)
	if code != 0 || result.Roles == nil || !result.Roles.Imports {
		t.Fatalf("init exited %d with roles %+v, want 0 and import rules", code, result.Roles)
	}
	policy := readProjectFile(t, project, ".anti-slop/go-arch-lint.yml")
	requireAll(t, ".anti-slop/go-arch-lint.yml", policy, `"feature-billing":`, `"feature-shipping":`)
	for _, odd := range []string{"[odd]", "{odd}"} {
		if strings.Contains(policy, odd) {
			t.Errorf("the policy names the directory %s:\n%s", odd, policy)
		}
	}
}

// The notices task copies the source of a dependency whose licence requires it into
// third_party/licenses, with its own go.mod. go-arch-lint reads those files as the project's
// and finds no component for them, so the policy leaves the folder out and names none of it.
func TestInitArchLintSkipsLicenceNotices(t *testing.T) {
	bin := rolesBinary(t)
	files := map[string]string{}
	maps.Copy(files, layerBase)
	files["third_party/licenses/github.com/hashicorp/go-memdb/memdb.go"] = "package memdb\n"
	files["third_party/licenses/github.com/hashicorp/go-memdb/go.mod"] = "module github.com/hashicorp/go-memdb\n\ngo 1.27\n"
	project, _ := layerFixture(t, files)
	result, code := initRoles(t, bin, project, layerRoleFlags...)
	if code != 0 || result.Roles == nil || !result.Roles.Imports {
		t.Fatalf("init exited %d with roles %+v, want 0 and import rules", code, result.Roles)
	}
	policy := readProjectFile(t, project, ".anti-slop/go-arch-lint.yml")
	requireAll(t, ".anti-slop/go-arch-lint.yml", policy, `- ".anti-slop"`, `- "third_party/licenses"`, `"feature-billing":`)
	if strings.Contains(strings.ReplaceAll(policy, `- "third_party/licenses"`, ""), "third_party") {
		t.Errorf("the policy names a folder under third_party/licenses:\n%s", policy)
	}
	for _, p := range result.Roles.Packages {
		if strings.HasPrefix(p.Package, "third_party/") {
			t.Errorf("init listed the copied package %s", p.Package)
		}
	}
	if _, code := initRoles(t, bin, project, layerRoleFlags...); code != 0 {
		t.Fatalf("second init exited %d, want 0", code)
	}
	if again := readProjectFile(t, project, ".anti-slop/go-arch-lint.yml"); again != policy {
		t.Errorf("a second init changed the policy:\n%s\nwas\n%s", again, policy)
	}
}

const itosModule = "example.invalid/itos"

// itosFlags declare the layout of itos-container, which the docs give for Go: an
// engine's domain and port folders are core and its other folders adapters, a
// slice's command, domain and port folders are the feature and its other folders
// adapters the feature owns, and cmd is entry.
var itosFlags = []string{
	"--roles", "core=internal/engine/*/domain/**,internal/engine/*/port/**",
	"--roles", "features=internal/slices/*/command/**,internal/slices/*/domain/**,internal/slices/*/port/**",
	"--roles", "adapters=internal/engine/**,internal/slices/**",
	"--roles", "entry=cmd/**",
	"--roles", "features:doctor=internal/slices/doctor/**",
	"--roles", "features:run=internal/slices/run/**",
}

func goImports(pkg string, imports ...string) string {
	var b strings.Builder
	b.WriteString("package " + pkg + "\n")
	if len(imports) > 0 {
		b.WriteString("\nimport (\n")
		for _, path := range imports {
			b.WriteString("\t_ \"" + path + "\"\n")
		}
		b.WriteString(")\n")
	}
	return b.String()
}

// itosBase holds the allowed edges of the table in the issue: a feature imports
// core's port, an adapter a feature owns imports core and its feature, and entry
// imports an engine's adapter and a feature's adapter.
var itosBase = map[string]string{
	"go.mod": "module " + itosModule + "\n\ngo 1.27\n",
	"internal/engine/readiness/domain/domain.go":      goImports("domain"),
	"internal/engine/readiness/domain/domain_test.go": goImports("domain"),
	"internal/engine/readiness/port/port.go":          goImports("port", itosModule+"/internal/engine/readiness/domain"),
	"internal/engine/readiness/disk/disk.go":          goImports("disk", itosModule+"/internal/engine/readiness/domain"),
	"internal/slices/doctor/command/command.go":       goImports("command", itosModule+"/internal/engine/readiness/port"),
	"internal/slices/doctor/inspection/inspection.go": goImports("inspection",
		itosModule+"/internal/engine/readiness/domain", itosModule+"/internal/slices/doctor/command"),
	"internal/slices/run/command/command.go": goImports("command"),
	"cmd/itos-container/main.go": "package main\n\nimport (\n\t_ \"" + itosModule + "/internal/engine/readiness/disk\"\n\t_ \"" +
		itosModule + "/internal/slices/doctor/inspection\"\n)\n\nfunc main() {}\n",
}

// itosChange adds the reported edges, one file each, and the allowed imports of
// the third-party packages the project names for core.
var itosChange = map[string]string{
	// rule 1 and 4: a feature imports an adapter
	"internal/slices/doctor/command/command.go": goImports("command",
		itosModule+"/internal/engine/readiness/port", itosModule+"/internal/engine/readiness/disk"),
	// rule 2: core imports an adapter, a framework, and the named packages
	"internal/engine/readiness/domain/domain.go": goImports("domain",
		itosModule+"/internal/engine/readiness/disk", "github.com/spf13/cobra", "github.com/shopspring/decimal"),
	"internal/engine/readiness/domain/domain_test.go": goImports("domain", "pgregory.net/rapid", "github.com/spf13/cobra"),
	// rule 3: a feature imports another feature
	"internal/slices/run/command/command.go": goImports("command", itosModule+"/internal/slices/doctor/command"),
	// rule 4: an adapter imports another feature, and entry wires adapters
	"internal/slices/doctor/inspection/inspection.go": goImports("inspection",
		itosModule+"/internal/engine/readiness/domain", itosModule+"/internal/slices/doctor/command", itosModule+"/internal/slices/run/command"),
	"cmd/itos-container/main.go": "package main\n\nimport (\n\t_ \"" + itosModule + "/internal/engine/readiness/disk\"\n\t_ \"" +
		itosModule + "/internal/slices/doctor/inspection\"\n\t_ \"" + itosModule + "/internal/engine/readiness/port\"\n)\n\nfunc main() {}\n",
}

func TestInitCoreFeatureRoles(t *testing.T) {
	bin := rolesBinary(t)
	project, base := layerFixture(t, itosBase)
	result, code := initRoles(t, bin, project, itosFlags...)
	if code != 0 || result.Roles == nil || !result.Roles.Declared || !result.Roles.Imports {
		t.Fatalf("init exited %d with roles %+v, want 0, declared and import rules", code, result.Roles)
	}
	want := "cmd/itos-container entry\ninternal/engine/readiness/disk adapters\ninternal/engine/readiness/domain core\n" +
		"internal/engine/readiness/port core\ninternal/slices/doctor/command features doctor\n" +
		"internal/slices/doctor/inspection adapters doctor\ninternal/slices/run/command features run"
	if got := assignments(result); !sameWords(got, want) {
		t.Errorf("assignments were\n%s\nwant\n%s", got, want)
	}
	config := readProjectFile(t, project, "anti-slop.yaml")
	requireAll(t, "anti-slop.yaml", config, "  roles:\n    - name: core\n", "    - name: features\n", "    - name: adapters\n", "    - name: entry\n",
		"  features:\n    - name: doctor\n", "  core_imports: []\n", "  core_test_imports: []\n")
	policy := readProjectFile(t, project, ".anti-slop/go-arch-lint.yml")
	requireAll(t, "the policy", policy, `"feature-doctor":`, `"feature-run":`, `"adapters-doctor":`, `"core":`, `"adapters":`, `"entry":`)
	if strings.Contains(policy, "vendors:") || strings.Contains(policy, "depOnAnyVendor") {
		t.Errorf("a core that names no third-party package has vendors:\n%s", policy)
	}
	if got := depsOf(policy, "feature-doctor"); strings.Contains(got, "adapters") || strings.Contains(got, "run") {
		t.Errorf("a feature may import an adapter or another feature in\n%s", got)
	}
	if got := depsOf(policy, "core"); strings.Contains(got, "adapters") || strings.Contains(got, "feature") {
		t.Errorf("core may import an adapter or a feature in\n%s", got)
	}
	requireAll(t, "the doctor's adapters", depsOf(policy, "adapters-doctor"), `- "feature-doctor"`, `- "core"`)
	requireAll(t, "entry", depsOf(policy, "entry"), "anyProjectDeps: true")

	// Core names the packages it may use, one for its code and one for its tests.
	named := strings.Replace(config, "  core_imports: []\n", "  core_imports:\n    - github.com/shopspring/decimal\n", 1)
	named = strings.Replace(named, "  core_test_imports: []\n", "  core_test_imports:\n    - pgregory.net/rapid\n", 1)
	writeProjectFile(t, project, "anti-slop.yaml", named)
	if _, code := initRoles(t, bin, project); code != 0 {
		t.Fatalf("init with core's imports named exited %d, want 0", code)
	}
	requireAll(t, "the policy", readProjectFile(t, project, ".anti-slop/go-arch-lint.yml"),
		"vendors:", `- "github.com/shopspring/decimal"`, `- "github.com/shopspring/decimal/**"`, `- "pgregory.net/rapid"`, "canUse:")

	for name, content := range itosChange {
		writeProjectFile(t, project, name, content)
		gitIn(t, project, "add", name)
	}
	gitIn(t, project, "commit", "-q", "-m", "change")
	out := lintRunner(t, project, base)
	requireAll(t, "the lint task", out,
		"internal/slices/doctor/command/command.go:", "[go-arch-lint] feature-doctor shouldn't depend on "+itosModule+"/internal/engine/readiness/disk",
		"internal/engine/readiness/domain/domain.go:", "[go-arch-lint] core shouldn't depend on "+itosModule+"/internal/engine/readiness/disk",
		"[go-arch-lint] core shouldn't depend on github.com/spf13/cobra",
		"internal/engine/readiness/domain/domain_test.go:",
		"internal/slices/run/command/command.go:", "[go-arch-lint] feature-run shouldn't depend on "+itosModule+"/internal/slices/doctor/command",
		"internal/slices/doctor/inspection/inspection.go:", "[go-arch-lint] adapters-doctor shouldn't depend on "+itosModule+"/internal/slices/run/command")
	for _, allowed := range []string{"shopspring", "rapid", "cmd/itos-container", "readiness/port\"", "adapters-doctor shouldn't depend on " + itosModule + "/internal/engine"} {
		if strings.Contains(out, allowed) {
			t.Errorf("the lint task named an allowed import, %s:\n%s", allowed, out)
		}
	}
	if got := strings.Count(out, "shouldn't depend on"); got != 6 {
		t.Errorf("the lint task reported %d imports, want the 6 forbidden ones:\n%s", got, out)
	}
}

// A project that declared its roles under the former names has nothing to edit:
// init reads domain as core, cmd as entry and slices as features, and writes the
// new names back.
func TestInitRenamesOldRoles(t *testing.T) {
	bin := rolesBinary(t)
	const old = `# Mine.
version: 1
go:
  module: example.invalid/misleading
  roles:
    - name: domain
      paths:
        - internal/adapters/**
    - name: adapters
      paths:
        - internal/domain
    - name: cmd
      paths:
        - app
  slices:
    - name: billing
      paths:
        - internal/billing/**
doc_caps: {}
`
	project := rolesProject(t, map[string]string{"anti-slop.yaml": old})
	result, code := initRoles(t, bin, project)
	if code != 0 || result.Roles == nil || !result.Roles.Declared {
		t.Fatalf("init exited %d with roles %+v, want 0 and declared", code, result.Roles)
	}
	config := readProjectFile(t, project, "anti-slop.yaml")
	requireAll(t, "anti-slop.yaml", config, "- name: core\n", "- name: adapters\n", "- name: entry\n", "  features:\n    - name: billing\n",
		"- internal/adapters/**\n", "- app\n", "- internal/billing/**\n")
	for _, former := range []string{"name: domain", "name: cmd", "slices:"} {
		if strings.Contains(config, former) {
			t.Errorf("init kept the former name %q:\n%s", former, config)
		}
	}
	want := "app entry\ninternal/adapters core\ninternal/billing features billing\n" +
		"internal/billing/ledger features billing\ninternal/domain adapters\ntools/gen none"
	if got := assignments(result); !sameWords(got, want) {
		t.Errorf("the former names assigned\n%s\nwant\n%s", got, want)
	}
	if _, code := initRoles(t, bin, project); code != 0 {
		t.Fatalf("second init exited %d, want 0", code)
	}
	if again := readProjectFile(t, project, "anti-slop.yaml"); again != config {
		t.Errorf("a second init changed the file it had renamed:\n%s\nwas\n%s", again, config)
	}
	byFlags := rolesProject(t, nil)
	if _, code := initRoles(t, bin, byFlags, "--roles", "domain=internal/adapters/**", "--roles", "adapters=internal/domain",
		"--roles", "cmd=app", "--roles", "slices:billing=internal/billing/**"); code != 0 {
		t.Fatalf("init with the former names exited %d, want 0", code)
	}
	viaFlags := readProjectFile(t, byFlags, "anti-slop.yaml")
	requireAll(t, "anti-slop.yaml", viaFlags, "- name: core\n", "- name: entry\n", "  features:\n    - name: billing\n")
	if strings.Contains(viaFlags, "name: domain") || strings.Contains(viaFlags, "slices:") {
		t.Errorf("flags with the former names wrote them:\n%s", viaFlags)
	}
}

// depsOf is the block of a component's rules in a generated policy, the one under deps.
func depsOf(policy, name string) string {
	_, deps, _ := strings.Cut(policy, "\ndeps:\n")
	return section("deps:\n"+deps, `  "`+name+`":`)
}
