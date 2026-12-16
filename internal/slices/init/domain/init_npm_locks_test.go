package domain

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withoutRegistry leaves init no tool to run, so a lock it writes was not resolved on the day.
// The two projects of a test stand for the registry before and after a publish: a resolver
// would answer them differently, and init has none to ask.
func withoutRegistry(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
}

// snapshotTree is every file under dir, by slash-separated name.
func snapshotTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(dir, name)
		files[filepath.ToSlash(relative)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestInitializeWritesTheSameTypeScriptLocksOffline(t *testing.T) {
	bin := initBinary(t)
	withoutRegistry(t)
	var first map[string]string
	for run := range 2 {
		project := t.TempDir()
		writeInitFile(t, project, "index.ts", []byte("export {}\n"), 0o600)
		if code, stdout, stderr := invokeInit(t, bin, project); code != 0 {
			t.Fatalf("init exited %d; stdout %s, stderr %s", code, stdout, stderr)
		}
		got := snapshotTree(t, project)
		for _, name := range []string{
			".mise/locks/npm-oxlint/1.92.0/aube-lock.yaml", ".mise/locks/npm-oxlint/1.92.0/package.json",
			".mise/locks/npm-interfere-landmines/0.3.2/aube-lock.yaml", ".mise/locks/npm-interfere-landmines/0.3.2/package.json",
		} {
			if got[name] == "" {
				t.Errorf("init wrote no %s", name)
			}
		}
		if !strings.Contains(got[".mise/locks/npm-interfere-landmines/0.3.2/aube-lock.yaml"], "(oxlint@1.92.0)") {
			t.Errorf("the landmines lock does not resolve Oxlint to the pinned 1.92.0")
		}
		if run == 0 {
			first = got
		} else if !maps.Equal(first, got) {
			t.Errorf("a second project got different files")
		}
	}
}

// copyUpgradeFixture writes the output of anti-slop v0.1.23 for a TypeScript project into dir,
// as that release wrote it. Its Landmines graph, which has no header, resolves the peer Oxlint
// to 1.97.0 and so differs from the graph the release ships at the same path. Its TypeScript
// inputs are written here, since a TypeScript file in testdata would make this repository one.
func copyUpgradeFixture(t *testing.T, dir string) {
	t.Helper()
	source := filepath.Join("testdata", "upgrade-v0.1.23")
	for name, data := range snapshotTree(t, source) {
		writeInitFile(t, dir, name, []byte(data), 0o600)
	}
	writeInitFile(t, dir, "index.ts", []byte("export const value = 1\n"), 0o600)
	writeInitFile(t, dir, "package.json", []byte("{}\n"), 0o600)
	writeInitFile(t, dir, "tsconfig.json", []byte("{}\n"), 0o600)
}

const (
	upgradeLandmines = ".mise/locks/npm-interfere-landmines/0.3.2/aube-lock.yaml"
	upgradeOxlint    = ".mise/locks/npm-oxlint/1.92.0/aube-lock.yaml"
)

func TestInitUpgradesATypeScriptProjectFromV0123InPlace(t *testing.T) {
	bin := initBinary(t)
	withoutRegistry(t)
	project := t.TempDir()
	copyUpgradeFixture(t, project)
	before := snapshotTree(t, project)
	if !strings.Contains(before[upgradeLandmines], "(oxlint@1.97.0)") {
		t.Fatal("the v0.1.23 fixture does not resolve Landmines to Oxlint 1.97.0")
	}
	if code, stdout, stderr := invokeInit(t, bin, project); code != 0 {
		t.Fatalf("init exited %d, want 0; stdout %s, stderr %s", code, stdout, stderr)
	}
	after := snapshotTree(t, project)
	if strings.Contains(after[upgradeLandmines], "1.97.0") || !strings.Contains(after[upgradeLandmines], "(oxlint@1.92.0)") {
		t.Errorf("init did not update the Landmines graph to Oxlint 1.92.0")
	}
	if after[upgradeOxlint] != before[upgradeOxlint] {
		t.Errorf("init changed the Oxlint graph, which the release ships as it was")
	}
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(after[upgradeLandmines])))
	if !strings.Contains(after["mise.lock"], `path = ".mise/locks/npm-interfere-landmines/0.3.2", digest = "`+digest+`"`) {
		t.Errorf("mise.lock does not pin the updated Landmines graph by %s:\n%s", digest, after["mise.lock"])
	}
	if strings.Contains(after["mise.lock"], "0f33c9aa2672e3318d4e1d3b04cd57b9a6635e3fd7cc52fd9757c94333a502ce") {
		t.Errorf("mise.lock keeps the digest of the old Landmines graph")
	}
	for _, name := range []string{"anti-slop.yaml", "index.ts", "package.json", "tsconfig.json", "oxlintrc.json"} {
		if after[name] != before[name] {
			t.Errorf("init changed %s", name)
		}
	}
	if code, stdout, stderr := invokeInit(t, bin, project); code != 0 {
		t.Fatalf("second init exited %d; stdout %s, stderr %s", code, stdout, stderr)
	}
	if again := snapshotTree(t, project); !maps.Equal(after, again) {
		t.Errorf("a second init changed the files")
	}
}

func TestInitUpgradeKeepsTheProjectsOwnPinsAndLocks(t *testing.T) {
	bin := initBinary(t)
	withoutRegistry(t)
	project := t.TempDir()
	copyUpgradeFixture(t, project)
	pin := "\n[tools]\n\"github:example/tool\" = \"2.0.0\"\n"
	entry := "\n[[tools.\"github:example/tool\"]]\nversion = \"2.0.0\"\nbackend = \"github:example/tool\"\nspecifiers = [\"2.0.0\"]\n"
	mise, err := os.ReadFile(filepath.Join(project, "mise.toml"))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.ReadFile(filepath.Join(project, "mise.lock"))
	if err != nil {
		t.Fatal(err)
	}
	own := strings.Replace(string(mise), "\n[tools]\n", pin, 1)
	if own == string(mise) {
		t.Fatal("the fixture's mise.toml has no [tools] table to add the project's pin to")
	}
	writeInitFile(t, project, "mise.toml", []byte(own), 0o600)
	writeInitFile(t, project, "mise.lock", append(lock, entry...), 0o600)
	if code, stdout, stderr := invokeInit(t, bin, project); code != 0 {
		t.Fatalf("init exited %d, want 0; stdout %s, stderr %s", code, stdout, stderr)
	}
	after := snapshotTree(t, project)
	if !strings.Contains(after["mise.toml"], "\"github:example/tool\" = \"2.0.0\"") {
		t.Errorf("init lost the project's pin:\n%s", after["mise.toml"])
	}
	if !strings.Contains(after["mise.lock"], strings.TrimLeft(entry, "\n")) {
		t.Errorf("init lost the project's lock entry:\n%s", after["mise.lock"])
	}
}

func TestInitRefusesAnEditedLockGraphOfV0123(t *testing.T) {
	bin := initBinary(t)
	withoutRegistry(t)
	project := t.TempDir()
	copyUpgradeFixture(t, project)
	edited := snapshotTree(t, project)[upgradeLandmines] + "# the project's own edit\n"
	writeInitFile(t, project, upgradeLandmines, []byte(edited), 0o600)
	before := snapshotTree(t, project)
	checkInitConfigurationFailure(t, bin, project, upgradeLandmines+" already exists and differs")
	if after := snapshotTree(t, project); !maps.Equal(before, after) {
		t.Errorf("a refused init changed the files")
	}
}

func TestInitRefusesAnEditedLockManifestOfV0123(t *testing.T) {
	bin := initBinary(t)
	withoutRegistry(t)
	project := t.TempDir()
	copyUpgradeFixture(t, project)
	const manifest = ".mise/locks/npm-interfere-landmines/0.3.2/package.json"
	edited := strings.Replace(snapshotTree(t, project)[manifest], `"private": true,`, `"private": true,`+"\n  "+`"description": "the project's own",`, 1)
	writeInitFile(t, project, manifest, []byte(edited), 0o600)
	before := snapshotTree(t, project)
	if !strings.Contains(before[manifest], "the project's own") {
		t.Fatal("the fixture's manifest took no edit")
	}
	checkInitConfigurationFailure(t, bin, project, manifest+" already exists and differs")
	if after := snapshotTree(t, project); !maps.Equal(before, after) {
		t.Errorf("a refused init changed the files")
	}
}
