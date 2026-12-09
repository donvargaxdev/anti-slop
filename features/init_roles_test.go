package features

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The packages' names say the opposite of what they are: the folder called
// domain holds an adapter and the one called adapters holds the domain, so a
// tool that guessed a role from a name would get every one wrong.
var misleadingModule = map[string]string{
	"go.mod":                       "module example.invalid/misleading // not a template\n\ngo 1.27\n",
	"app/main.go":                  "package main\n\nfunc main() {}\n",
	"internal/domain/store.go":     "package domain\n",
	"internal/adapters/rules.go":   "package adapters\n",
	"internal/billing/invoice.go":  "package billing\n",
	"internal/billing/ledger/l.go": "package ledger\n",
	"tools/gen/gen.go":             "package gen\n",
}

var roleFlags = []string{
	"--roles", "core=internal/adapters/**",
	"--roles", "adapters=internal/domain",
	"--roles", "entry=app",
	"--roles", "features:billing=internal/billing/**",
}

const equivalentConfig = `# Written by hand, with a comment init must leave alone.
version: 1
go:
  module: example.invalid/misleading
  roles:
    - name: core
      paths:
        - internal/adapters/**
    - name: adapters
      paths:
        - internal/domain
    - name: entry
      paths:
        - app
  features:
    - name: billing
      paths:
        - internal/billing/**
doc_caps: {}
`

type initResult struct {
	Schema int
	OK     bool
	Roles  *struct {
		Declared  bool
		Imports   bool
		Coverage  bool
		Vulncheck bool
		Notices   bool
		Packages  []struct{ Package, Role, Slice string }
	}
	Problems []struct{ Rule, Message string }
}

func TestInitDeclaredGoRoles(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("no declaration guesses no role", func(t *testing.T) {
		project := rolesProject(t, nil)
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || result.Roles.Declared {
			t.Fatalf("init exited %d with roles %+v, want 0 and none declared", code, result.Roles)
		}
		if got := len(result.Roles.Packages); got != 6 {
			t.Errorf("init listed %d packages, want 6: %+v", got, result.Roles.Packages)
		}
		for _, p := range result.Roles.Packages {
			if p.Role != "" || p.Slice != "" {
				t.Errorf("package %s was given role %q and slice %q without a declaration", p.Package, p.Role, p.Slice)
			}
		}
		config := readProjectFile(t, project, "anti-slop.yaml")
		for _, want := range []string{"version: 1\n", "module: example.invalid/misleading\n", "roles: []\n", "features: []\n", "core_imports: []\n", "core_test_imports: []\n"} {
			if !strings.Contains(config, want) {
				t.Errorf("generated anti-slop.yaml lacks %q:\n%s", want, config)
			}
		}
	})
	t.Run("flags and config give the same assignments", func(t *testing.T) {
		byFlags := rolesProject(t, nil)
		fromFlags, code := initRoles(t, bin, byFlags, roleFlags...)
		if code != 0 || !fromFlags.Roles.Declared {
			t.Fatalf("init with flags exited %d with roles %+v", code, fromFlags.Roles)
		}
		byConfig := rolesProject(t, map[string]string{"anti-slop.yaml": equivalentConfig})
		fromConfig, code := initRoles(t, bin, byConfig)
		if code != 0 || !fromConfig.Roles.Declared {
			t.Fatalf("init with config exited %d with roles %+v", code, fromConfig.Roles)
		}
		if a, b := assignments(fromFlags), assignments(fromConfig); a != b {
			t.Errorf("flags assigned\n%s\nbut the equivalent config assigned\n%s", a, b)
		}
		want := "app entry\ninternal/adapters core\ninternal/billing features billing\n" +
			"internal/billing/ledger features billing\ninternal/domain adapters\ntools/gen none"
		if got := assignments(fromFlags); !sameWords(got, want) {
			t.Errorf("assignments were\n%s\nwant\n%s", got, want)
		}
		if got := readProjectFile(t, byConfig, "anti-slop.yaml"); got != equivalentConfig {
			t.Errorf("init rewrote a configuration it already agreed with:\n%s", got)
		}
		text := runInit(t, bin, byConfig)
		if !strings.Contains(text.stdout, "internal/domain: role adapters") || text.code != 0 {
			t.Errorf("init printed\n%s", text.stdout)
		}
	})
	t.Run("a second init keeps unrelated settings", func(t *testing.T) {
		project := rolesProject(t, nil)
		initRoles(t, bin, project, roleFlags...)
		edited := strings.Replace(readProjectFile(t, project, "anti-slop.yaml"), "  features:\n", "  features:\n    - name: tooling\n      paths:\n        - tools/**\n", 1)
		writeProjectFile(t, project, "anti-slop.yaml", edited)
		result, code := initRoles(t, bin, project, "--roles", "core=internal/domain")
		if code != 0 {
			t.Fatalf("second init exited %d", code)
		}
		config := readProjectFile(t, project, "anti-slop.yaml")
		for _, want := range []string{"- name: adapters", "- name: entry", "- name: billing", "- name: tooling", "- internal/domain\n"} {
			if !strings.Contains(config, want) {
				t.Errorf("second init lost %q:\n%s", want, config)
			}
		}
		if strings.Contains(config, "internal/adapters/**\n    - name: adapters") {
			t.Errorf("second init kept the replaced globs of core:\n%s", config)
		}
		for _, p := range result.Roles.Packages {
			if p.Package == "tools/gen" && (p.Role != "features" || p.Slice != "tooling") {
				t.Errorf("tools/gen was %q in %q, want the slice tooling", p.Role, p.Slice)
			}
		}
	})
	t.Run("a bad declaration is refused before anything is written", func(t *testing.T) {
		project := rolesProject(t, nil)
		result, code := initRoles(t, bin, project, "--roles", "layers=internal/**", "--roles", "core=../x", "--roles", "entry")
		if code != 80 || len(result.Problems) != 3 || result.Problems[0].Rule != "init.roles" {
			t.Errorf("init exited %d with %+v, want 80 and three init.roles problems", code, result.Problems)
		}
		if _, err := os.Stat(filepath.Join(project, "anti-slop.yaml")); !os.IsNotExist(err) {
			t.Errorf("init wrote a configuration for a refused declaration: %v", err)
		}
		if _, err := os.Stat(filepath.Join(project, "mise.toml")); !os.IsNotExist(err) {
			t.Errorf("init wrote mise.toml for a refused declaration: %v", err)
		}
	})
	t.Run("a configuration the format refuses is not written over", func(t *testing.T) {
		const bad = "version: 1\ngo:\n  layers: []\n"
		project := rolesProject(t, map[string]string{"anti-slop.yaml": bad})
		result, code := initRoles(t, bin, project)
		if code != 82 || len(result.Problems) != 1 || result.Problems[0].Rule != "init.configuration" ||
			!strings.Contains(result.Problems[0].Message, "go.layers") {
			t.Errorf("init exited %d with %+v, want 82 naming go.layers", code, result.Problems)
		}
		if got := readProjectFile(t, project, "anti-slop.yaml"); got != bad {
			t.Errorf("init changed a configuration it refused:\n%s", got)
		}
	})
	t.Run("roles need Go source", func(t *testing.T) {
		project := t.TempDir()
		writeProjectFile(t, project, "README.md", "# Notes\n")
		result, code := initRoles(t, bin, project, "--roles", "entry=app")
		if code != 80 || len(result.Problems) != 1 || result.Problems[0].Rule != "init.roles" {
			t.Errorf("init exited %d with %+v, want 80 and an init.roles problem", code, result.Problems)
		}
	})
}

// builtRoles is the binary the role tests share: one build serves all of them,
// as a build for each is what a slow runner's time goes to. It is built in the
// first test that asks, and removed when the package's tests end.
var builtRoles struct {
	once sync.Once
	dir  string
	bin  string
	err  error
}

func rolesBinary(t *testing.T) string {
	t.Helper()
	builtRoles.once.Do(func() {
		root, err := moduleRoot()
		if err != nil {
			builtRoles.err = err
			return
		}
		builtRoles.dir, builtRoles.err = os.MkdirTemp("", "anti-slop-roles-")
		if builtRoles.err != nil {
			return
		}
		builtRoles.bin, builtRoles.err = build(root, builtRoles.dir)
	})
	if builtRoles.err != nil {
		t.Fatal(builtRoles.err)
	}
	return builtRoles.bin
}

func TestMain(m *testing.M) {
	code := m.Run()
	if builtRoles.dir != "" {
		_ = os.RemoveAll(builtRoles.dir)
	}
	if builtLicenses.root != "" {
		_ = os.RemoveAll(builtLicenses.root)
	}
	if builtItosCC.dir != "" {
		_ = os.RemoveAll(builtItosCC.dir)
	}
	if builtVulncheck.root != "" {
		_ = os.RemoveAll(builtVulncheck.root)
	}
	os.Exit(code)
}

func sameWords(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}

// assignments is each package's role and slice, one line a package.
func assignments(r initResult) string {
	var b strings.Builder
	for _, p := range r.Roles.Packages {
		role := p.Role
		if role == "" {
			role = "none"
		}
		b.WriteString(p.Package + " " + role + " " + p.Slice + "\n")
	}
	return b.String()
}

func rolesProject(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range misleadingModule {
		writeProjectFile(t, dir, name, content)
	}
	for name, content := range extra {
		writeProjectFile(t, dir, name, content)
	}
	return dir
}

func writeProjectFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readProjectFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

type textRun struct {
	code           int
	stdout, stderr string
}

func runInit(t *testing.T, bin, project string, args ...string) textRun {
	t.Helper()
	useSecretScanTools(t)
	cmd := exec.CommandContext(t.Context(), bin, append([]string{"init"}, args...)...)
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "ANTI_SLOP_JSON=0")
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

func initRoles(t *testing.T, bin, project string, args ...string) (initResult, int) {
	t.Helper()
	run := runInit(t, bin, project, append([]string{"--json"}, args...)...)
	var result initResult
	if err := json.Unmarshal([]byte(run.stdout), &result); err != nil {
		t.Fatalf("init printed %q, stderr %q: %v", run.stdout, run.stderr, err)
	}
	return result, run.code
}

func TestInitRolesGlobs(t *testing.T) {
	bin := rolesBinary(t)
	files := map[string]string{
		"go.mod": "module example.invalid/globs\n", "main.go": "package main\n",
		"a/x.go": "package a\n", "a/b/x.go": "package b\n", "a/b/c/x.go": "package c\n",
		"ab/x.go": "package ab\n", "a1/x.go": "package a1\n", "ax/y/x.go": "package y\n",
	}
	for _, tc := range []struct {
		glob string
		want string
	}{
		{"a", "a"},
		{"a/**", "a a/b a/b/c"},
		{"a/*", "a/b"},
		{"a?", "a1 ab"},
		{"*", "a a1 ab"},
		{"**", ". a a/b a/b/c a1 ab ax/y"},
		{".", "."},
		{"a/**/c", "a/b/c"},
		{"a/**/b", "a/b"},
		{"a*/y", "ax/y"},
		{"nothing/**", ""},
	} {
		project := t.TempDir()
		for name, content := range files {
			writeProjectFile(t, project, name, content)
		}
		result, code := initRoles(t, bin, project, "--roles", "entry="+tc.glob)
		if code != 0 {
			t.Errorf("--roles entry=%s exited %d", tc.glob, code)
			continue
		}
		var got []string
		for _, p := range result.Roles.Packages {
			if p.Role == "entry" {
				got = append(got, p.Package)
			}
		}
		if !sameWords(strings.Join(got, " "), tc.want) {
			t.Errorf("--roles entry=%s named %q, want %q", tc.glob, got, tc.want)
		}
	}
}

func TestInitRolesRefusals(t *testing.T) {
	bin := rolesBinary(t)
	for name, tc := range map[string]struct{ flag, want string }{
		"no equals":      {"core", "write it as role=glob"},
		"unknown role":   {"layers=x", "is not one of core, features, adapters, entry"},
		"slice on core":  {"core:x=a", "only features takes a feature name"},
		"bad slice name": {"features:b a=a", "is not a name of letters"},
		"empty slice":    {"features:=a", "is not a name of letters"},
		"empty glob":     {"entry=a,,b", "is empty"},
		"dotdot":         {"entry=../x", "from the project root"},
		"dot segment":    {"entry=./x", "from the project root"},
		"leading slash":  {"entry=/x", "empty path segment"},
		"mixed globstar": {"entry=a**", "mixes **"},
		"bracket":        {"entry=a[b]", "no glob supports"},
	} {
		result, code := initRoles(t, bin, rolesProject(t, nil), "--roles", tc.flag)
		if code != 80 || len(result.Problems) == 0 || !strings.Contains(result.Problems[0].Message, tc.want) {
			t.Errorf("%s: init exited %d with %+v, want 80 saying %q", name, code, result.Problems, tc.want)
		}
	}
	for name, tc := range map[string]struct{ config, want string }{
		"empty":           {"", "holds no document"},
		"not YAML":        {"version: [1\n", "not YAML"},
		"two documents":   {equivalentConfig + "---\n" + equivalentConfig, "more than one document"},
		"anchor":          {"version: 1\ngo: &g\n  roles: []\n", "go: uses an anchor"},
		"alias":           {"version: 1\nx: &a 1\ngo:\n  module: *a\n", "uses an alias"},
		"merge key":       {"version: 1\ngo:\n  <<: {roles: []}\n", "has a key that is not a string"},
		"custom tag":      {"version: 1\ngo:\n  module: !foo bar\n", "uses the tag !foo"},
		"duplicate key":   {"version: 1\nversion: 1\n", "version: is given twice"},
		"duplicate deep":  {"version: 1\ngo:\n  module: a\n  module: b\n", "go.module: is given twice"},
		"not a mapping":   {"- a\n", "is not a mapping"},
		"no version":      {"go:\n  module: m\n", "version: is required"},
		"old version":     {"version: 2\n", "is not a version this tool reads"},
		"string version":  {"version: one\n", "version: is not an integer"},
		"unknown key":     {"version: 1\nlayers: []\n", "layers: is not a key of the format"},
		"unknown role":    {"version: 1\ngo:\n  roles:\n    - name: cmd\n      path: []\n", "go.roles[0].path: is not a key"},
		"go not a map":    {"version: 1\ngo: []\n", "go: is not a mapping"},
		"roles not list":  {"version: 1\ngo:\n  roles: {}\n", "go.roles: is not a list"},
		"slices not list": {"version: 1\ngo:\n  slices: x\n", "go.slices: is not a list"},
		"module number":   {"version: 1\ngo:\n  module: 7\n", "go.module: is not a string"},
		"name number":     {"version: 1\ngo:\n  roles:\n    - name: 7\n      paths: [a]\n", "go.roles[0].name: is not a string"},
		"path number":     {"version: 1\ngo:\n  roles:\n    - name: cmd\n      paths: [7]\n", "go.roles[0].paths[0]: is not a string"},
		"item not map":    {"version: 1\ngo:\n  slices: [x]\n", "go.slices[0]: is not a mapping"},
		"paths not list":  {"version: 1\ngo:\n  slices:\n    - name: a\n      paths: x\n", "go.slices[0].paths: is not a list"},
		"role twice":      {"version: 1\ngo:\n  roles:\n    - {name: cmd, paths: [a]}\n    - {name: cmd, paths: [b]}\n", `"entry" is listed twice`},
		"no paths":        {"version: 1\ngo:\n  roles:\n    - name: cmd\n      paths: []\n", "lists no glob"},
		"bad glob":        {"version: 1\ngo:\n  slices:\n    - name: a\n      paths: ['a/**b']\n", "go.features[0].paths[0]:"},
		"large":           {"version: 1\n#" + strings.Repeat("x", 1<<20) + "\n", "larger than"},
	} {
		project := rolesProject(t, map[string]string{"anti-slop.yaml": tc.config})
		result, code := initRoles(t, bin, project)
		if code != 82 || len(result.Problems) != 1 || !strings.Contains(result.Problems[0].Message, tc.want) {
			t.Errorf("%s: init exited %d with %+v, want 82 saying %q", name, code, result.Problems, tc.want)
		}
		if got := readProjectFile(t, project, "anti-slop.yaml"); got != tc.config {
			t.Errorf("%s: init changed a configuration it refused", name)
		}
	}
	for name, tc := range map[string]struct{ config, want string }{
		"comment only":         {"# nothing here\n", "holds no document"},
		"bare document marker": {"---\n", "the document: is not a mapping"},
		"marker with comment":  {"--- # nothing\n", "the document: is not a mapping"},
		"marker and end":       {"---\n...\n", "the document: is not a mapping"},
	} {
		project := rolesProject(t, map[string]string{"anti-slop.yaml": tc.config})
		result, code := initRoles(t, bin, project)
		if code != 82 || len(result.Problems) == 0 || !strings.Contains(result.Problems[0].Message, tc.want) {
			t.Errorf("%s: init exited %d with %+v, want 82 saying %q", name, code, result.Problems, tc.want)
		}
		if got := readProjectFile(t, project, "anti-slop.yaml"); got != tc.config {
			t.Errorf("%s: init changed a configuration it refused", name)
		}
	}
	project := rolesProject(t, map[string]string{"anti-slop.yaml": "version: 1\nx: 1\ngo:\n  y: 2\n  module: 3\n"})
	if result, _ := initRoles(t, bin, project); len(result.Problems) != 1 ||
		strings.Count(result.Problems[0].Message, "is not a key of the format") != 2 ||
		!strings.Contains(result.Problems[0].Message, "go.module: is not a string") {
		t.Errorf("init did not name every problem at once: %+v", result.Problems)
	}
}

func TestInitRolesReadsTheProjectSafely(t *testing.T) {
	bin := rolesBinary(t)
	for name, make := range map[string]func(dir string){
		"configuration is a directory": func(dir string) {
			if err := os.Mkdir(filepath.Join(dir, "anti-slop.yaml"), 0o750); err != nil {
				t.Fatal(err)
			}
		},
		"go.mod is a directory": func(dir string) {
			if err := os.Remove(filepath.Join(dir, "go.mod")); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(dir, "go.mod"), 0o750); err != nil {
				t.Fatal(err)
			}
		},
		"configuration links out of the project": func(dir string) {
			outside := filepath.Join(t.TempDir(), "outside.yaml")
			if err := os.WriteFile(outside, []byte(equivalentConfig), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(dir, "anti-slop.yaml")); err != nil {
				t.Skip("no symbolic links here")
			}
		},
	} {
		project := rolesProject(t, nil)
		make(project)
		if result, code := initRoles(t, bin, project); code != 82 || len(result.Problems) != 1 || result.Problems[0].Rule != "init.configuration" {
			t.Errorf("%s: init exited %d with %+v, want 82", name, code, result.Problems)
		}
	}
	project := rolesProject(t, map[string]string{"go.mod": "go 1.27\n", "vendor/v/v.go": "package v\n", "node_modules/n/n.go": "package n\n"})
	result, code := initRoles(t, bin, project)
	if code != 0 || len(result.Roles.Packages) != 6 {
		t.Fatalf("init without a module exited %d with %+v", code, result.Roles)
	}
	if config := readProjectFile(t, project, "anti-slop.yaml"); strings.Contains(config, "module") {
		t.Errorf("init wrote a module it did not find:\n%s", config)
	}
}
