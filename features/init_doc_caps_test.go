package features

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// defaultDocCaps is what init writes for the documents an agent reads whole at every start.
const defaultDocCaps = "doc_caps:\n" +
	"  AGENTS.md: 8192\n" +
	"  MAP.md: 2048\n" +
	"  docs/architecture/01-introduction-and-goals.md: 2048\n" +
	"  docs/architecture/02-architecture-constraints.md: 2048\n" +
	"  docs/architecture/09-architecture-decisions.md: 2048\n"

// capRuleFile is the Vale rule of a cap of 8192, the one the AGENTS.md section names.
const capRuleFile = ".anti-slop/vale/Cap8192/Size.yml"

// projectSnapshot is every file of the project by its path, without the Git directory.
func projectSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestInitDocCaps(t *testing.T) {
	bin := rolesBinary(t)
	fixtures := map[string]map[string]string{
		"a module": {
			"go.mod":    "module example.invalid/capped\n\ngo 1.27\n",
			"main.go":   "package main\n\nfunc main() {}\n",
			"AGENTS.md": "# Agents\n",
		},
		"no go.mod, with Go source": {
			"main.go":   "package main\n\nfunc main() {}\n",
			"AGENTS.md": "# Agents\n",
		},
		"no go.mod and no Go": {
			"AGENTS.md": "# Agents\n",
		},
	}
	for name, files := range fixtures {
		t.Run(name, func(t *testing.T) {
			project := t.TempDir()
			for file, content := range files {
				writeProjectFile(t, project, file, content)
			}
			if run := runInit(t, bin, project); run.code != 0 {
				t.Fatalf("init exited %d: %s%s", run.code, run.stdout, run.stderr)
			}
			if config := readProjectFile(t, project, "anti-slop.yaml"); !strings.Contains(config, defaultDocCaps) {
				t.Errorf("anti-slop.yaml lacks the default caps:\n%s", config)
			}
			ini := readProjectFile(t, project, ".vale.ini")
			requireAll(t, ".vale.ini", ini, "\n[AGENTS.md]\nBasedOnStyles = ai-tells, Cap8192\n",
				"\n[MAP.md]\nBasedOnStyles = ai-tells, Cap2048\n", "\n[docs/architecture/09-architecture-decisions.md]\nBasedOnStyles = ai-tells, Cap2048\n")
			if got := strings.Count(ini, "[MAP.md]"); got != 1 {
				t.Errorf(".vale.ini has %d MAP.md sections, want 1", got)
			}
			requireAll(t, capRuleFile, readProjectFile(t, project, capRuleFile),
				"extends: occurrence\n", "scope: raw\n", "max: 8192\n", "token: '(?s).'\n", "level: error\n")
			if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(".anti-slop/vale/Cap2048/Size.yml"))); err != nil {
				t.Errorf("one rule is written for each distinct cap: %v", err)
			}
			requireAll(t, ".anti-slop/reviewdog-caps.yml", readProjectFile(t, project, ".anti-slop/reviewdog-caps.yml"),
				"doc-caps:", "--filter='.Name matches \"^Cap[0-9]\"'")
			requireAll(t, "mise.toml", readProjectFile(t, project, "mise.toml"),
				"-filter-mode=nofilter -reporter=local")
			if strings.Contains(readProjectFile(t, project, ".reviewdog.yml"), "doc-caps") {
				t.Error("the cap check runs in the diff-filtered configuration")
			}

			before := projectSnapshot(t, project)
			if run := runInit(t, bin, project); run.code != 0 {
				t.Fatalf("second init exited %d: %s%s", run.code, run.stdout, run.stderr)
			}
			if after := projectSnapshot(t, project); !maps.Equal(before, after) {
				t.Errorf("a second init changed the project:\nbefore %v\nafter  %v", slicesOfKeys(before), slicesOfKeys(after))
			}

			edited := strings.Replace(before["anti-slop.yaml"], "AGENTS.md: 8192", "AGENTS.md: 4096\n  NOTES.md: 100\n  data/export.json: 50", 1)
			writeProjectFile(t, project, "anti-slop.yaml", edited)
			if run := runInit(t, bin, project); run.code != 0 {
				t.Fatalf("init after an edit exited %d: %s%s", run.code, run.stdout, run.stderr)
			}
			if got := readProjectFile(t, project, "anti-slop.yaml"); got != edited {
				t.Errorf("init did not keep the edited caps:\n%s", got)
			}
			requireAll(t, ".vale.ini after the edit", readProjectFile(t, project, ".vale.ini"),
				"\n[AGENTS.md]\nBasedOnStyles = ai-tells, Cap4096\n", "\n[NOTES.md]\nBasedOnStyles = ai-tells, Cap100\n", "\n[data/export.json]\nBasedOnStyles = Cap50\n")
			requireAll(t, ".anti-slop/vale/Cap4096/Size.yml", readProjectFile(t, project, ".anti-slop/vale/Cap4096/Size.yml"), "max: 4096\n")
			settled := projectSnapshot(t, project)
			if run := runInit(t, bin, project); run.code != 0 {
				t.Fatalf("init after the edit exited %d: %s%s", run.code, run.stdout, run.stderr)
			}
			if after := projectSnapshot(t, project); !maps.Equal(settled, after) {
				t.Errorf("init changed the project again after the edit")
			}
		})
	}
}

func TestInitDocCapsRefusals(t *testing.T) {
	bin := rolesBinary(t)
	for name, tc := range map[string]struct{ config, want string }{
		"a glob":           {"version: 1\ndoc_caps:\n  'docs/*.md': 10\n", "doc_caps.docs/*.md: names a path with '*'"},
		"a bracket":        {"version: 1\ndoc_caps:\n  'a]b.md': 10\n", "names a path with ']'"},
		"a parent":         {"version: 1\ndoc_caps:\n  ../a.md: 10\n", "has a .. segment"},
		"an absolute":      {"version: 1\ndoc_caps:\n  /etc/a.md: 10\n", "has an empty segment"},
		"zero":             {"version: 1\ndoc_caps:\n  a.md: 0\n", "0 is not a size from 1 to"},
		"a string":         {"version: 1\ndoc_caps:\n  a.md: big\n", "doc_caps.a.md: is not an integer"},
		"not a mapping":    {"version: 1\ndoc_caps: [a]\n", "doc_caps: is not a mapping"},
		"an empty path":    {"version: 1\ndoc_caps:\n  '': 10\n", "doc_caps.: is empty"},
		"a space":          {"version: 1\ndoc_caps:\n  'a b.md': 10\n", "names a path with ' '"},
		"a dot segment":    {"version: 1\ndoc_caps:\n  ./a.md: 10\n", "has a . segment"},
		"a trailing slash": {"version: 1\ndoc_caps:\n  docs/: 10\n", "has an empty segment"},
		"too large":        {"version: 1\ndoc_caps:\n  a.md: 1073741825\n", "is not a size from 1 to"},
		"negative":         {"version: 1\ndoc_caps:\n  a.md: -1\n", "is not a size from 1 to"},
		"a path twice":     {"version: 1\ndoc_caps:\n  a.md: 1\n  a.md: 2\n", "doc_caps.a.md: is given twice"},
	} {
		project := t.TempDir()
		writeProjectFile(t, project, "AGENTS.md", "# Agents\n")
		writeProjectFile(t, project, "anti-slop.yaml", tc.config)
		result, code := initRoles(t, bin, project)
		if code != 82 || len(result.Problems) != 1 || !strings.Contains(result.Problems[0].Message, tc.want) {
			t.Errorf("%s: init exited %d with %+v, want 82 saying %q", name, code, result.Problems, tc.want)
		}
		if got := readProjectFile(t, project, "anti-slop.yaml"); got != tc.config {
			t.Errorf("%s: init changed a configuration it refused", name)
		}
	}
}

// A project that names only some documents keeps exactly those: init adds no default cap. One
// that then empties the map has no cap left.
func TestInitDocCapsKeepsOnlyNamedCaps(t *testing.T) {
	bin := rolesBinary(t)
	project := t.TempDir()
	writeProjectFile(t, project, "AGENTS.md", "# Agents\n")
	config := "version: 1\ndoc_caps:\n  MAP.md: 2048\n"
	writeProjectFile(t, project, "anti-slop.yaml", config)
	if run := runInit(t, bin, project); run.code != 0 {
		t.Fatalf("init exited %d: %s%s", run.code, run.stdout, run.stderr)
	}
	ini := readProjectFile(t, project, ".vale.ini")
	requireAll(t, ".vale.ini", ini, "\n[MAP.md]\nBasedOnStyles = ai-tells, Cap2048\n")
	if strings.Contains(ini, "[AGENTS.md]") {
		t.Error("init added a default cap the project did not list")
	}
	requireAll(t, ".anti-slop/vale/Cap2048/Size.yml", readProjectFile(t, project, ".anti-slop/vale/Cap2048/Size.yml"), "max: 2048\n")
	if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(capRuleFile))); err == nil {
		t.Error("init wrote a rule for a cap no path uses")
	}
	if got := readProjectFile(t, project, "anti-slop.yaml"); got != config {
		t.Errorf("init changed the listed caps:\n%s", got)
	}

	// A map the project emptied is kept empty: it chose to cap nothing.
	const none = "version: 1\ndoc_caps: {}\n"
	writeProjectFile(t, project, "anti-slop.yaml", none)
	if run := runInit(t, bin, project); run.code != 0 {
		t.Fatalf("init with no caps exited %d: %s%s", run.code, run.stdout, run.stderr)
	}
	if got := readProjectFile(t, project, ".vale.ini"); strings.Contains(got, "[MAP.md]") || strings.Contains(got, "[AGENTS.md]") {
		t.Errorf("init capped a document the project chose not to cap:\n%s", got)
	}
	if got := readProjectFile(t, project, "anti-slop.yaml"); got != none {
		t.Errorf("init changed a configuration that caps nothing:\n%s", got)
	}
}

func slicesOfKeys(m map[string]string) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
