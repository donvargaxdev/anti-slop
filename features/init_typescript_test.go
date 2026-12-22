package features

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The pnpm layout of issue #153: an API and a web app that each hold the routes of two
// features, a core package and an API client. The names in each package.json are the ones an
// import writes.
var pnpmLayout = map[string]string{
	"package.json":                     `{"name": "shop", "private": true, "devDependencies": {"typescript": "^5"}}`,
	"pnpm-workspace.yaml":              "packages:\n  - apps/*\n  - packages/*\n",
	"apps/api/package.json":            `{"name": "@app/api", "dependencies": {"hono": "^4", "@app/core": "workspace:*", "zod": "^3"}}`,
	"apps/web/package.json":            `{"name": "@app/web", "dependencies": {"react": "^19", "@app/core": "workspace:*", "@app/api-client": "workspace:*"}}`,
	"packages/core/package.json":       `{"name": "@app/core", "dependencies": {"zod": "^3"}, "devDependencies": {"fast-check": "^4"}}`,
	"packages/api-client/package.json": `{"name": "@app/api-client", "peerDependencies": {"zod": "^3"}}`,
	"packages/core/src/index.ts":       "export {};\n",
	"apps/api/src/server.ts":           "export {};\n",
	"apps/api/src/store/db.ts":         "export {};\n",
	"apps/api/src/routes/x/handler.ts": "export {};\n",
	"apps/api/src/routes/y/handler.ts": "export {};\n",
	"apps/web/src/main.tsx":            "export {};\n",
	"apps/web/src/routes/x/view.tsx":   "export {};\n",
	"apps/web/src/routes/y/view.tsx":   "export {};\n",
}

// layoutFlags declare the roles of pnpmLayout the way issue #153 does. Features x and y are
// named alone, so their files have the features role.
var layoutFlags = []string{
	"--roles", "core=packages/core/**",
	"--roles", "adapters=apps/api/src/store/**,packages/api-client/**",
	"--roles", "entry=apps/api/src/server.ts,apps/web/src/main.tsx",
	"--roles", "features:x=apps/api/src/routes/x/**,apps/web/src/routes/x/**",
	"--roles", "features:y=apps/api/src/routes/y/**,apps/web/src/routes/y/**",
}

// layoutConfig is what layoutFlags save, with the packages core may import.
const layoutConfig = `version: 1
typescript:
  roles:
    - name: core
      paths:
        - packages/core/**
    - name: adapters
      paths:
        - apps/api/src/store/**
        - packages/api-client/**
    - name: entry
      paths:
        - apps/api/src/server.ts
        - apps/web/src/main.tsx
  features:
    - name: x
      paths:
        - apps/api/src/routes/x/**
        - apps/web/src/routes/x/**
    - name: "y"
      paths:
        - apps/api/src/routes/y/**
        - apps/web/src/routes/y/**
  core_imports:
    - zod
  core_test_imports:
    - fast-check
`

// previousOxlintConfig is the oxlintrc.json that init wrote before it held import boundaries.
const previousOxlintConfig = `{
  "extends": [".anti-slop/landmines/configs/recommended.json"],
  "ignorePatterns": [".anti-slop/**"]
}
`

func typeScriptProject(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range pnpmLayout {
		writeProjectFile(t, dir, name, content)
	}
	for name, content := range extra {
		writeProjectFile(t, dir, name, content)
	}
	return dir
}

// initTypeScript runs init in project and returns its exit code and output. Unlike runInit it
// needs no secret scanner, as it commits nothing, so it runs wherever the binary does.
func initTypeScript(t *testing.T, bin, project string, args ...string) textRun {
	t.Helper()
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

// initOK is initTypeScript for a run that must succeed.
func initOK(t *testing.T, bin, project string, args ...string) textRun {
	t.Helper()
	run := initTypeScript(t, bin, project, args...)
	if run.code != 0 {
		t.Fatalf("init exited %d:\n%s%s", run.code, run.stdout, run.stderr)
	}
	return run
}

func TestInitTypeScriptRoles(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("no roles gives no boundary and guesses none", func(t *testing.T) {
		project := typeScriptProject(t, nil)
		initOK(t, bin, project)
		if config := readProjectFile(t, project, "oxlintrc.json"); strings.Contains(config, "overrides") || strings.Contains(config, "no-restricted-imports") || !strings.Contains(config, "landmines") {
			t.Errorf("init wrote boundaries nobody declared, or lost the landmines extension:\n%s", config)
		}
		if config := readProjectFile(t, project, "anti-slop.yaml"); strings.Contains(config, "typescript:") {
			t.Errorf("init wrote a TypeScript declaration nobody made:\n%s", config)
		}
	})
	t.Run("flags save the declaration and a second init replays it", func(t *testing.T) {
		project := typeScriptProject(t, nil)
		first := initOK(t, bin, project, layoutFlags...)
		if !strings.Contains(first.stdout, "TypeScript roles declared") {
			t.Errorf("init printed\n%s", first.stdout)
		}
		config := readProjectFile(t, project, "anti-slop.yaml")
		for _, want := range []string{"typescript:\n", "- name: core\n", "- apps/api/src/server.ts\n", "- name: x\n", `- name: "y"`, "core_imports: []\n", "core_test_imports: []\n"} {
			if !strings.Contains(config, want) {
				t.Errorf("anti-slop.yaml lacks %q:\n%s", want, config)
			}
		}
		if strings.Contains(config, "go:") {
			t.Errorf("a project with no Go got a go declaration:\n%s", config)
		}
		files := map[string]string{}
		for _, name := range []string{"anti-slop.yaml", "oxlintrc.json", ".reviewdog.yml", "mise.toml", "mise.lock"} {
			files[name] = readProjectFile(t, project, name)
		}
		initOK(t, bin, project)
		for name, before := range files {
			if after := readProjectFile(t, project, name); after != before {
				t.Errorf("a second init with no flags changed %s:\n%s", name, after)
			}
		}
		if runner := readProjectFile(t, project, ".reviewdog.yml"); !strings.Contains(runner, "oxlint --config oxlintrc.json --format checkstyle") {
			t.Errorf("the reviewdog runner for oxlint is gone:\n%s", runner)
		}
	})
	t.Run("flags and the equivalent file give the same configuration", func(t *testing.T) {
		byFlags := typeScriptProject(t, nil)
		initOK(t, bin, byFlags, layoutFlags...)
		byConfig := typeScriptProject(t, map[string]string{"anti-slop.yaml": noAllowances})
		initOK(t, bin, byConfig)
		if a, b := readProjectFile(t, byFlags, "oxlintrc.json"), readProjectFile(t, byConfig, "oxlintrc.json"); a != b {
			t.Errorf("the flags gave\n%s\nbut the equivalent file gave\n%s", a, b)
		}
		if got := readProjectFile(t, byConfig, "anti-slop.yaml"); !strings.Contains(got, strings.TrimPrefix(noAllowances, "version: 1\n")) {
			t.Errorf("init rewrote a configuration it agreed with:\n%s", got)
		}
	})
	t.Run("the allowed packages lift core's restrictions, and tests' further", func(t *testing.T) {
		project := typeScriptProject(t, map[string]string{"anti-slop.yaml": layoutConfig})
		initOK(t, bin, project)
		config := readOxlint(t, readProjectFile(t, project, "oxlintrc.json"))
		production := restrictedNames(t, config, "packages/core/**")
		tests := restrictedNames(t, config, "packages/core/**/*.test.*", "packages/core/**/*.spec.*", "packages/core/**/__tests__/**")
		if production["zod"] || !production["fast-check"] || !production["hono"] || !production["react"] || production["@app/core"] {
			t.Errorf("core's production files restrict %v, want fast-check, hono and react, and not zod or core's own name", production)
		}
		if tests["zod"] || tests["fast-check"] || !tests["hono"] || !tests["react"] {
			t.Errorf("core's tests restrict %v, want hono and react, and neither zod nor fast-check", tests)
		}
	})
	t.Run("a flag replaces its role and keeps the others and the allowances", func(t *testing.T) {
		project := typeScriptProject(t, map[string]string{"anti-slop.yaml": layoutConfig})
		initOK(t, bin, project, "--roles", "core=packages/api-client/**")
		config := readProjectFile(t, project, "anti-slop.yaml")
		for _, want := range []string{"- packages/api-client/**\n    - name: adapters", "- name: entry", "- name: x\n", "- zod\n", "- fast-check\n"} {
			if !strings.Contains(config, want) {
				t.Errorf("anti-slop.yaml lacks %q:\n%s", want, config)
			}
		}
		if strings.Contains(config, "- packages/core/**") {
			t.Errorf("the flag left the globs it replaced:\n%s", config)
		}
	})
	t.Run("a dependency added later is restricted by the next init", func(t *testing.T) {
		project := typeScriptProject(t, map[string]string{"anti-slop.yaml": layoutConfig})
		initOK(t, bin, project)
		if restricted := restrictedNames(t, readOxlint(t, readProjectFile(t, project, "oxlintrc.json")), "packages/core/**"); restricted["left-pad"] {
			t.Fatalf("core restricts left-pad before anything depends on it")
		}
		writeProjectFile(t, project, "packages/core/package.json", `{"name": "@app/core", "dependencies": {"zod": "^3", "left-pad": "^1"}, "devDependencies": {"fast-check": "^4"}}`)
		initOK(t, bin, project)
		if restricted := restrictedNames(t, readOxlint(t, readProjectFile(t, project, "oxlintrc.json")), "packages/core/**"); !restricted["left-pad"] {
			t.Errorf("the next init did not restrict the new dependency left-pad")
		}
	})
	t.Run("the earlier generated config is upgraded and the project's own is not", func(t *testing.T) {
		project := typeScriptProject(t, map[string]string{"oxlintrc.json": previousOxlintConfig})
		initOK(t, bin, project, layoutFlags...)
		if config := readProjectFile(t, project, "oxlintrc.json"); !strings.Contains(config, "no-restricted-imports") {
			t.Errorf("the earlier generated oxlintrc.json was not upgraded:\n%s", config)
		}
		const own = "{\n  \"rules\": {\"no-debugger\": \"error\"}\n}\n"
		mine := typeScriptProject(t, map[string]string{"oxlintrc.json": own})
		run := initTypeScript(t, bin, mine, layoutFlags...)
		if run.code != 82 || !strings.Contains(run.stderr, "oxlintrc.json") {
			t.Errorf("init over the project's own oxlintrc.json exited %d:\n%s%s", run.code, run.stdout, run.stderr)
		}
		if got := readProjectFile(t, mine, "oxlintrc.json"); got != own {
			t.Errorf("init changed the project's own oxlintrc.json:\n%s", got)
		}
	})
	t.Run("dropping the roles takes the boundaries away again", func(t *testing.T) {
		project := typeScriptProject(t, nil)
		initOK(t, bin, project, layoutFlags...)
		writeProjectFile(t, project, "anti-slop.yaml", "version: 1\n")
		initOK(t, bin, project)
		if config := readProjectFile(t, project, "oxlintrc.json"); config != previousOxlintConfig {
			t.Errorf("oxlintrc.json still holds boundaries:\n%s", config)
		}
	})
	t.Run("a refused declaration writes nothing", func(t *testing.T) {
		for name, tc := range map[string]struct {
			config string
			flags  []string
		}{
			"an import that is no package name": {"version: 1\ntypescript:\n  core_imports: [\"a/b/c\"]\n", nil},
			"a role of the wrong name":          {"version: 1\ntypescript:\n  roles:\n    - name: ui\n      paths: [a]\n", nil},
			"a bad glob":                        {"", []string{"--roles", "core=../x"}},
			"a key the format does not list":    {"version: 1\ntypescript:\n  module: x\n", nil},
		} {
			project := typeScriptProject(t, nil)
			if tc.config != "" {
				writeProjectFile(t, project, "anti-slop.yaml", tc.config)
			}
			if run := initTypeScript(t, bin, project, tc.flags...); run.code != 80 && run.code != 82 {
				t.Errorf("%s: init exited %d, want a refusal", name, run.code)
			}
			if _, err := os.Stat(filepath.Join(project, "oxlintrc.json")); !os.IsNotExist(err) {
				t.Errorf("%s: init wrote oxlintrc.json for a refused declaration", name)
			}
		}
	})
	t.Run("a package.json that names a dependency no package has is refused", func(t *testing.T) {
		project := typeScriptProject(t, map[string]string{"apps/api/package.json": `{"name": "@app/api", "dependencies": {"a*b": "1"}}`})
		run := initTypeScript(t, bin, project, layoutFlags...)
		if run.code != 82 || !strings.Contains(run.stderr, "apps/api/package.json") {
			t.Errorf("init exited %d:\n%s%s", run.code, run.stdout, run.stderr)
		}
	})
	t.Run("a project of documents still refuses roles", func(t *testing.T) {
		project := t.TempDir()
		writeProjectFile(t, project, "README.md", "# Notes\n")
		if run := initTypeScript(t, bin, project, "--roles", "entry=app"); run.code != 80 {
			t.Errorf("init exited %d, want 80:\n%s%s", run.code, run.stdout, run.stderr)
		}
	})
	t.Run("in a project with Go the flags stay Go's", func(t *testing.T) {
		project := typeScriptProject(t, map[string]string{"go.mod": "module example.invalid/both\n\ngo 1.27\n", "tools/gen.go": "package main\n\nfunc main() {}\n"})
		initOK(t, bin, project, "--roles", "entry=tools")
		config := readProjectFile(t, project, "anti-slop.yaml")
		if !strings.Contains(config, "go:\n") || strings.Contains(config, "typescript:") || !strings.Contains(config, "- tools\n") {
			t.Errorf("the flag did not declare Go's entry alone:\n%s", config)
		}
	})
}

// oxlintConfig is the generated oxlintrc.json, read as JSON once its header comment is out.
type oxlintConfig struct {
	Extends        []string
	IgnorePatterns []string
	Overrides      []oxlintOverride
}

type oxlintOverride struct {
	Files []string
	Rules map[string][]json.RawMessage
}

// restricted is the options of no-restricted-imports.
type restricted struct {
	Paths    []struct{ Name, Message string }
	Patterns []struct {
		Group   []string
		Message string
	}
}

func readOxlint(t *testing.T, text string) oxlintConfig {
	t.Helper()
	var lines []string
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(line, "//") {
			lines = append(lines, line)
		}
	}
	var config oxlintConfig
	if err := json.Unmarshal([]byte(strings.Join(lines, "")), &config); err != nil {
		t.Fatalf("oxlintrc.json is not JSON with comments: %v\n%s", err, text)
	}
	return config
}

// restrictions are the no-restricted-imports options of the override, which must be the
// rule at the severity "error" with one options object, as Oxlint reads it.
func (o oxlintOverride) restrictions(t *testing.T) restricted {
	t.Helper()
	rule := o.Rules["no-restricted-imports"]
	var severity string
	var options restricted
	if len(rule) != 2 || json.Unmarshal(rule[0], &severity) != nil || json.Unmarshal(rule[1], &options) != nil || severity != "error" {
		t.Fatalf("override for %v holds no no-restricted-imports of the form [\"error\", {...}]: %s", o.Files, rule)
	}
	return options
}

// restrictedNames are the module names that the last override whose files are exactly the globs
// restricts by their name.
func restrictedNames(t *testing.T, config oxlintConfig, globs ...string) map[string]bool {
	t.Helper()
	for _, o := range slices.Backward(config.Overrides) {
		if slices.Equal(o.Files, globs) {
			names := map[string]bool{}
			for _, p := range o.restrictions(t).Paths {
				names[p.Name] = true
			}
			return names
		}
	}
	t.Fatalf("no override has the files %q: %+v", globs, config.Overrides)
	return nil
}

// noAllowances is layoutConfig with no package allowed for core, which is what the flags of
// layoutFlags save.
var noAllowances = strings.NewReplacer("  core_imports:\n    - zod\n", "  core_imports: []\n", "  core_test_imports:\n    - fast-check\n", "  core_test_imports: []\n").Replace(layoutConfig)
