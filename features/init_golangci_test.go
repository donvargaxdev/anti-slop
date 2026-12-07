package features

import (
	"strings"
	"testing"
)

const (
	golangciFile = ".golangci.yml"
	// ownGolangci is a project's own golangci-lint v2 configuration: its comments carry
	// the why of each rule, its default is standard and its funlen limit is its own.
	ownGolangci = `# The linters this project holds itself to.
version: "2"

linters:
  # Standard keeps the vet and unused checks on.
  default: standard
  enable:
    # Architecture: no package reaches into another's internals.
    - depguard
    - funlen
  settings:
    depguard:
      rules:
        domain:
          # The domain knows no adapter.
          files: ["**/domain/**"]
          deny:
            - pkg: os
    funlen:
      lines: 100
      statements: 60
    forbidigo:
      forbid:
        # Waiting by sleeping hides a race.
        - pattern: ^time\.Sleep$
          pkg: ^time$
          msg: Wait for the operation to signal readiness instead of sleeping.
        - pattern: ^fmt\.Print.*$
          msg: Use the logger.
  exclusions:
    rules:
      # Tests may be long.
      - path: '_test\.go$'
        linters: [funlen, gosec]
`
	ownCustomGCL = "# The custom build.\nversion: v2.9.0\nname: own-gcl\ndestination: bin\nplugins:\n  - module: example.invalid/own-plugin\n    path: ./own\n"
)

func golangciProject(t *testing.T, config string) string {
	t.Helper()
	project := t.TempDir()
	writeProjectFile(t, project, "go.mod", hooksMod)
	writeProjectFile(t, project, "main.go", hooksMain)
	writeProjectFile(t, project, golangciFile, config)
	return project
}

func TestInitMergesAnExistingGolangciConfig(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("keeps the project's own and adds init's, once", func(t *testing.T) {
		project := golangciProject(t, ownGolangci)
		writeProjectFile(t, project, ".custom-gcl.yml", ownCustomGCL)
		first := runInit(t, bin, project)
		if first.code != 0 {
			t.Fatalf("init exited %d:\n%s%s", first.code, first.stdout, first.stderr)
		}
		got := readProjectFile(t, project, golangciFile)
		for _, kept := range []string{
			"# The linters this project holds itself to.", "# Standard keeps the vet and unused checks on.", "default: standard",
			"- depguard", "# Architecture: no package reaches into another's internals.", "# The domain knows no adapter.",
			"lines: 100", "statements: 60", "# Waiting by sleeping hides a race.", `^fmt\.Print.*$`, "msg: Use the logger.",
			"# Tests may be long.", "gosec",
		} {
			if !strings.Contains(got, kept) {
				t.Errorf("the project's %q is gone from\n%s", kept, got)
			}
		}
		for _, added := range []string{"- anti-slop", "- nolintlint", "- usetesting", "- forbidigo", "anti-slop:\n", "type: module", "usetesting:", "nolintlint:", "path-except"} {
			if !strings.Contains(got, added) {
				t.Errorf("init's %q is missing from\n%s", added, got)
			}
		}
		for _, once := range []string{"- funlen", `pattern: ^time\.Sleep$`, `pattern: ^runtime\.GOOS$`, "default:", "version:"} {
			if n := strings.Count(got, once); n != 1 {
				t.Errorf("%q appears %d times in\n%s", once, n, got)
			}
		}
		if strings.Contains(got, "default: none") {
			t.Errorf("init replaced the project's default:\n%s", got)
		}
		for _, left := range []string{"linters.default: standard", "linters.settings.funlen.lines: 100"} {
			if !strings.Contains(first.stderr, left) {
				t.Errorf("init does not say it kept %q:\n%s", left, first.stderr)
			}
		}
		custom := readProjectFile(t, project, ".custom-gcl.yml")
		for _, want := range []string{"# The custom build.", "version: v2.9.0", "name: own-gcl", "destination: bin", "example.invalid/own-plugin", "github.com/donvargaxdev/anti-slop-lint"} {
			if !strings.Contains(custom, want) {
				t.Errorf(".custom-gcl.yml lacks %q:\n%s", want, custom)
			}
		}

		second := runInit(t, bin, project)
		if second.code != 0 {
			t.Fatalf("the second init exited %d:\n%s%s", second.code, second.stdout, second.stderr)
		}
		if again := readProjectFile(t, project, golangciFile); again != got {
			t.Errorf("the second init changed %s:\n%s\nwas\n%s", golangciFile, again, got)
		}
		if again := readProjectFile(t, project, ".custom-gcl.yml"); again != custom {
			t.Errorf("the second init changed .custom-gcl.yml:\n%s\nwas\n%s", again, custom)
		}
	})
	t.Run("a later comment of the project survives another init", func(t *testing.T) {
		project := golangciProject(t, ownGolangci)
		mustInit(t, bin, project)
		first := readProjectFile(t, project, golangciFile)
		writeProjectFile(t, project, golangciFile, first+"# Added by the project afterwards.\n")
		mustInit(t, bin, project)
		if got := readProjectFile(t, project, golangciFile); !strings.Contains(got, "# Added by the project afterwards.") {
			t.Errorf("init dropped a later comment:\n%s", got)
		}
	})
	t.Run("an upgrade replaces only init's own entries", func(t *testing.T) {
		project := golangciProject(t, ownGolangci)
		mustInit(t, bin, project)
		got := readProjectFile(t, project, golangciFile)
		const marker = "# anti-slop init: managed by init, which updates it on a later run. Delete this line to make it yours."
		stale := strings.Replace(got, "max-same-issues: 0", "max-same-issues: 3", 1)
		stale = strings.Replace(stale, "    - depguard\n", "    - depguard\n    "+marker+"\n    - retired\n", 1)
		stale = strings.Replace(stale, "lines: 100", "lines: 90", 1)
		writeProjectFile(t, project, golangciFile, stale)
		mustInit(t, bin, project)
		want := strings.Replace(got, "lines: 100", "lines: 90", 1)
		if again := readProjectFile(t, project, golangciFile); again != want {
			t.Errorf("init did not restore its own entries and keep the project's:\n%s\nwant\n%s", again, want)
		}
	})
	t.Run("refuses a file that is not golangci-lint v2, and says why", func(t *testing.T) {
		for name, tc := range map[string]string{
			"version one":   "version: \"1\"\nlinters:\n  enable: [govet]\n",
			"no version":    "linters:\n  default: none\n",
			"not a mapping": "- version\n",
			"unparseable":   "version: \"2\"\nlinters: [\n",
			"two documents": "version: \"2\"\n---\nversion: \"2\"\n",
			"an empty file": "",
		} {
			t.Run(name, func(t *testing.T) {
				project := golangciProject(t, tc)
				run := runInit(t, bin, project)
				if run.code != 82 || !strings.Contains(run.stderr, golangciFile) {
					t.Fatalf("init exited %d, want 82 naming %s:\n%s%s", run.code, golangciFile, run.stdout, run.stderr)
				}
				if got := readProjectFile(t, project, golangciFile); got != tc {
					t.Errorf("init changed the refused file to\n%s", got)
				}
			})
		}
		project := golangciProject(t, "version: \"1\"\n")
		if run := runInit(t, bin, project); !strings.Contains(run.stderr, `version: "2"`) {
			t.Errorf("the message does not say what to change:\n%s", run.stderr)
		}
	})
}
