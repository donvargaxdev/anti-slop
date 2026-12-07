package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// marker is the comment init puts above each entry it adds.
const marker = "# anti-slop init: managed by init, which updates it on a later run. Delete this line to make it yours."

// configureGolangci runs init's Go configuration over a project that holds the
// given files and returns the project's directory and what Configure said.
func configureGolangci(t *testing.T, files map[string]string) (string, port.Failure) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir, (Disk{dir: dir}).Configure(t.Context(), port.Stacks{Go: true})
}

func configureAgain(t *testing.T, dir string) {
	t.Helper()
	if failure := (Disk{dir: dir}).Configure(t.Context(), port.Stacks{Go: true}); failure != nil {
		t.Fatalf("configure failed: %v", failure)
	}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGolangciMergeAddsInitsEntriesToAnAbsentSection(t *testing.T) {
	for name, existing := range map[string]string{
		"only a version":      "version: \"2\"\n",
		"an empty enable":     "version: \"2\"\nlinters:\n  enable:\n",
		"a flow enable":       "version: \"2\"\nlinters:\n  enable: [govet]\n",
		"an empty settings":   "version: \"2\"\nlinters:\n  settings:\n    forbidigo:\n",
		"an empty exclusions": "version: \"2\"\nlinters:\n  exclusions:\n    rules: []\n",
		"other sections":      "# mine\nversion: \"2\"\nrun:\n  timeout: 5m\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir, failure := configureGolangci(t, map[string]string{".golangci.yml": existing})
			if failure != nil {
				t.Fatal(failure)
			}
			merged := readFile(t, dir, ".golangci.yml")
			for _, want := range []string{"anti-slop", "usetesting", `pattern: ^time\.Sleep$`, `pattern: ^runtime\.GOOS$`, `pkg: ^runtime$`, "path-except", `text: time\.Sleep`, "max-same-issues: 0", "default"} {
				if want == "default" {
					if strings.Contains(merged, "default:") {
						t.Errorf("init set linters.default:\n%s", merged)
					}
					continue
				}
				if !strings.Contains(merged, want) {
					t.Errorf("the merge lacks %q:\n%s", want, merged)
				}
			}
			configureAgain(t, dir)
			if again := readFile(t, dir, ".golangci.yml"); again != merged {
				t.Errorf("a second configure changed the file:\n%s\nwas\n%s", again, merged)
			}
		})
	}
}

func TestGolangciMergeKeepsWhatTheProjectSet(t *testing.T) {
	const existing = `# mine
version: "2"
linters:
  default: all
  enable: [govet, funlen]
  settings:
    funlen:
      lines: 100
    nolintlint: {allow-unused: true}
    forbidigo:
      forbid:
        - ^time\.Sleep$
  exclusions:
    rules:
      - path: '_test\.go$'
        linters: [funlen]
`
	dir, failure := configureGolangci(t, map[string]string{".golangci.yml": existing})
	if failure != nil {
		t.Fatal(failure)
	}
	merged := readFile(t, dir, ".golangci.yml")
	for _, kept := range []string{"# mine", "default: all", "lines: 100", "allow-unused: true", "- ^time\\.Sleep$", "linters: [funlen]", "- govet"} {
		if !strings.Contains(merged, kept) {
			t.Errorf("the project's %q is gone:\n%s", kept, merged)
		}
	}
	for _, once := range []string{"- funlen", "^time\\.Sleep$", "path: '_test"} {
		if n := strings.Count(merged, once); n != 1 {
			t.Errorf("%q appears %d times:\n%s", once, n, merged)
		}
	}
	if strings.Contains(merged, "statements: -1") || strings.Contains(merged, "require-explanation") {
		t.Errorf("init added to settings the project holds:\n%s", merged)
	}
	if n := strings.Count(merged, `^runtime\.GOOS$`); n != 1 {
		t.Errorf("init's runtime.GOOS pattern appears %d times:\n%s", n, merged)
	}
	if !strings.Contains(merged, "- anti-slop") || !strings.Contains(merged, "usetesting:") {
		t.Errorf("init's own entries are missing:\n%s", merged)
	}
}

func TestGolangciMergeUpdatesOnlyItsOwnEntries(t *testing.T) {
	dir, failure := configureGolangci(t, map[string]string{
		".golangci.yml": "version: \"2\"\nlinters:\n  enable: [govet]\n  settings:\n    funlen:\n      lines: 90\n",
	})
	if failure != nil {
		t.Fatal(failure)
	}
	merged := readFile(t, dir, ".golangci.yml")
	edited := strings.Replace(merged, "- usetesting", "- usetesting\n    "+marker+"\n    - retired", 1)
	edited = strings.Replace(edited, "max-same-issues: 0", "max-same-issues: 9", 1)
	edited = strings.Replace(edited, "- forbidigo\n", "- forbidigo\n    - mine\n", 1)
	edited = strings.Replace(edited, "  settings:\n", "  settings:\n    "+marker+"\n    retiredsetting:\n      a: 1\n", 1)
	writeFile(t, dir, ".golangci.yml", edited)
	configureAgain(t, dir)
	got := readFile(t, dir, ".golangci.yml")
	if strings.Contains(got, "retired") || strings.Contains(got, "max-same-issues: 9") || !strings.Contains(got, "- mine") || !strings.Contains(got, "lines: 90") {
		t.Errorf("the upgrade is not only init's own:\n%s", got)
	}
}

func TestGolangciMergeRefuses(t *testing.T) {
	for name, tc := range map[string]struct{ existing, want string }{
		"version one":     {"version: \"1\"\n", `version: "2"`},
		"no version":      {"linters: {}\n", `version: "2"`},
		"a list":          {"- a\n", "not a YAML mapping"},
		"bad syntax":      {"version: \"2\"\nlinters: [\n", "cannot be parsed"},
		"two documents":   {"version: \"2\"\n---\nversion: \"2\"\n", "more than one"},
		"bad second":      {"version: \"2\"\n---\n[\n", "more than one"},
		"an empty file":   {"", `version: "2"`},
		"a version of 2x": {"version: 2.0\n", `version: "2"`},
	} {
		t.Run(name, func(t *testing.T) {
			dir, failure := configureGolangci(t, map[string]string{".golangci.yml": tc.existing})
			if failure == nil || !strings.Contains(failure.Error(), ".golangci.yml") || !strings.Contains(failure.Error(), tc.want) {
				t.Errorf("failure = %v, want one naming the file and %q", failure, tc.want)
			}
			if got := readFile(t, dir, ".golangci.yml"); got != tc.existing {
				t.Errorf("the refused file became\n%s", got)
			}
			if _, err := os.Stat(filepath.Join(dir, "mise.toml")); err == nil {
				t.Error("init wrote other files before refusing")
			}
		})
	}
}

func TestGolangciMergeHoldsAnEntryJSONCannotKey(t *testing.T) {
	const existing = "version: \"2\"\nlinters:\n  exclusions:\n    rules:\n      - {[a]: b}\n"
	dir, failure := configureGolangci(t, map[string]string{".golangci.yml": existing})
	if failure != nil {
		t.Fatal(failure)
	}
	if got := readFile(t, dir, ".golangci.yml"); !strings.Contains(got, "[a] : b") || !strings.Contains(got, "path-except") {
		t.Errorf("the merge is\n%s", got)
	}
}

func TestCustomGCLMergeKeepsTheProjectsBuild(t *testing.T) {
	dir, failure := configureGolangci(t, map[string]string{
		".custom-gcl.yml": "# build\nversion: v2.9.0\nplugins:\n  - module: example.invalid/own\n    path: ./own\n",
	})
	if failure != nil {
		t.Fatal(failure)
	}
	got := readFile(t, dir, ".custom-gcl.yml")
	for _, want := range []string{"# build", "version: v2.9.0", "example.invalid/own", "github.com/donvargaxdev/anti-slop-lint", "name: custom-gcl", "destination: .anti-slop"} {
		if !strings.Contains(got, want) {
			t.Errorf("the merge lacks %q:\n%s", want, got)
		}
	}
	configureAgain(t, dir)
	if again := readFile(t, dir, ".custom-gcl.yml"); again != got {
		t.Errorf("a second configure changed the file:\n%s", again)
	}
	empty, failure := configureGolangci(t, map[string]string{".custom-gcl.yml": ""})
	if failure != nil || !strings.Contains(readFile(t, empty, ".custom-gcl.yml"), "anti-slop-lint") {
		t.Errorf("an empty .custom-gcl.yml gave %v", failure)
	}
}

func TestConfigureRefusesAMergeTargetThatIsNotAFile(t *testing.T) {
	for _, name := range []string{".golangci.yml", ".custom-gcl.yml"} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
		failure := (Disk{dir: dir}).Configure(t.Context(), port.Stacks{Go: true})
		if failure == nil || !strings.Contains(failure.Error(), name+" must be a regular file") {
			t.Errorf("%s as a directory gave %v", name, failure)
		}
	}
}

func TestRunnerBuildsWhereTheProjectsCustomGCLPuts(t *testing.T) {
	for name, tc := range map[string]struct{ custom, want string }{
		"destination and name": {"name: mylint\ndestination: ./bin\n", "&& ./bin/mylint run "},
		"a name only":          {"name: mylint\n", "&& ./.anti-slop/mylint run "},
		"an odd path":          {"destination: \"my tools\"\n", "&& './my tools/custom-gcl' run "},
		"the default":          {"version: v2.9.0\n", "&& ./.anti-slop/custom-gcl run "},
	} {
		t.Run(name, func(t *testing.T) {
			dir, failure := configureGolangci(t, map[string]string{".custom-gcl.yml": tc.custom})
			if failure != nil {
				t.Fatal(failure)
			}
			if got := readFile(t, dir, ".reviewdog.yml"); !strings.Contains(got, tc.want) {
				t.Errorf(".reviewdog.yml lacks %q:\n%s", tc.want, got)
			}
			configureAgain(t, dir)
			if got := readFile(t, dir, ".reviewdog.yml"); !strings.Contains(got, tc.want) {
				t.Errorf("a second configure left\n%s", got)
			}
		})
	}
}

func TestRunnerCommandSurvivesYAMLSyntaxInTheCustomDestination(t *testing.T) {
	for name, tc := range map[string]struct{ destination, want string }{
		"a colon and space": {"my: tools", "&& './my: tools/custom-gcl' run "},
		"a comment mark":    {"my # tools", "&& './my # tools/custom-gcl' run "},
		"a plain path":      {"./bin", "&& ./bin/custom-gcl run "},
		"the default":       {".anti-slop", "&& ./.anti-slop/custom-gcl run "},
	} {
		t.Run(name, func(t *testing.T) {
			dir, failure := configureGolangci(t, map[string]string{".custom-gcl.yml": "destination: \"" + tc.destination + "\"\n"})
			if failure != nil {
				t.Fatal(failure)
			}
			var runner struct {
				Runner map[string]struct{ Cmd string } `yaml:"runner"`
			}
			if err := yaml.Unmarshal([]byte(readFile(t, dir, ".reviewdog.yml")), &runner); err != nil {
				t.Fatalf(".reviewdog.yml is not YAML: %v", err)
			}
			if got := runner.Runner["golangci-lint"].Cmd; !strings.Contains(got, tc.want) {
				t.Errorf("the runner command lacks %q: %s", tc.want, got)
			}
		})
	}
}

func TestCreatedConfigurationEntriesAreInitsToUpgrade(t *testing.T) {
	dir, failure := configureGolangci(t, nil)
	if failure != nil {
		t.Fatal(failure)
	}
	for _, name := range []string{".golangci.yml", ".custom-gcl.yml"} {
		if !strings.Contains(readFile(t, dir, name), marker) {
			t.Errorf("a created %s carries no ownership marker:\n%s", name, readFile(t, dir, name))
		}
	}
	created := readFile(t, dir, ".golangci.yml")
	writeFile(t, dir, ".golangci.yml", strings.Replace(created, "lines: 70", "lines: 99", 1))
	configureAgain(t, dir)
	if got := readFile(t, dir, ".golangci.yml"); got != created {
		t.Errorf("a second init left\n%s\nwant\n%s", got, created)
	}
}

func TestGolangciMergeResolvesAliasesBeforeChangingThem(t *testing.T) {
	for name, existing := range map[string]string{
		"enable is an alias": "version: \"2\"\nlinters:\n  exclusions:\n    rules:\n      - path: _test\\.go$\n        linters: &shared [forbidigo]\n  enable: *shared\n",
		"enable is anchored": "version: \"2\"\nlinters:\n  enable: &shared [forbidigo]\n  exclusions:\n    rules:\n      - path: _test\\.go$\n        linters: *shared\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir, failure := configureGolangci(t, map[string]string{".golangci.yml": existing})
			if failure != nil {
				t.Fatal(failure)
			}
			var cfg struct {
				Linters struct {
					Enable     []string `yaml:"enable"`
					Exclusions struct {
						Rules []struct {
							Path    string   `yaml:"path"`
							Linters []string `yaml:"linters"`
						} `yaml:"rules"`
					} `yaml:"exclusions"`
				} `yaml:"linters"`
			}
			if err := yaml.Unmarshal([]byte(readFile(t, dir, ".golangci.yml")), &cfg); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"forbidigo", "anti-slop", "funlen", "nolintlint", "usetesting"} {
				if !strings.Contains(strings.Join(cfg.Linters.Enable, " "), want) {
					t.Errorf("enable lacks %q: %v", want, cfg.Linters.Enable)
				}
			}
			kept := false
			for _, rule := range cfg.Linters.Exclusions.Rules {
				kept = kept || (rule.Path == `_test\.go$` && strings.Join(rule.Linters, " ") == "forbidigo")
			}
			if !kept {
				t.Errorf("the project's exclusion of forbidigo changed: %+v", cfg.Linters.Exclusions.Rules)
			}
			before := readFile(t, dir, ".golangci.yml")
			configureAgain(t, dir)
			if again := readFile(t, dir, ".golangci.yml"); again != before {
				t.Errorf("the second init changed the file:\n%s\nwas\n%s", again, before)
			}
		})
	}
}
