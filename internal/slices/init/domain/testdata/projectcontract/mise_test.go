package projectcontract

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	rolesconfig "github.com/donvargaxdev/anti-slop/internal/engine/roles/config"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/project"
)

const (
	miseFile = "mise.toml"
	lockFile = "mise.lock"
	// marker is the comment above each entry init writes into mise.toml.
	marker = "# " + ownedMarker
)

// ownMise is a project's own mise.toml: a task, a tool and a setting init does not write.
const ownMise = `# This project's tools.
[tools]
# The runtime the project builds with.
node = "24.1.0"

[env]
PROJECT = "fixture"

[tasks.test]
description = "Run the tests"
run = "go test ./..."
`

const ownLock = `lockfile_version = 3

[[tools.node]]
version = "24.1.0"
backend = "core:node"
`

func configureGo(t *testing.T, p fixture) map[string]string {
	t.Helper()
	if failure := p.Configure(t.Context(), port.Stacks{Go: true}); failure != nil {
		t.Fatalf("init: %v", failure)
	}
	return p.snapshot().files
}

// checkMiseMergesTheProjectsEntries holds an adapter to keeping what the project wrote in
// mise.toml and mise.lock, adding init's entries marked, and to changing nothing on a
// second run.
func checkMiseMergesTheProjectsEntries(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": nil, miseFile: []byte(ownMise), lockFile: []byte(ownLock)})
	first := configureGo(t, p)
	for _, kept := range []string{
		"# This project's tools.", "# The runtime the project builds with.", `node = "24.1.0"`,
		"[env]", `PROJECT = "fixture"`, "[tasks.test]", `run = "go test ./..."`,
	} {
		if !strings.Contains(first[miseFile], kept) {
			t.Errorf("the project's %q is gone from\n%s", kept, first[miseFile])
		}
	}
	for _, added := range []string{
		marker + "\nmin_version", marker + "\n\"github:golangci/golangci-lint\" = ", marker + "\n[tasks.lint]",
		marker + "\nlockfile = true",
	} {
		if !strings.Contains(first[miseFile], added) {
			t.Errorf("init's entry %q is not marked in\n%s", added, first[miseFile])
		}
	}
	if strings.Count(first[miseFile], "[tools]") != 1 || strings.Count(first[miseFile], "[settings]") != 1 {
		t.Errorf("init repeated a table of the project's:\n%s", first[miseFile])
	}
	for _, want := range []string{"[[tools.node]]", `backend = "core:node"`, `[[tools."github:golangci/golangci-lint"]]`} {
		if !strings.Contains(first[lockFile], want) {
			t.Errorf("the merged lock lacks %q:\n%s", want, first[lockFile])
		}
	}
	second := configureGo(t, p)
	if second[miseFile] != first[miseFile] || second[lockFile] != first[lockFile] {
		t.Errorf("a second init changed the files:\n%s\n---\n%s", first[miseFile], second[miseFile])
	}
}

// checkMiseDropsWhatInitNoLongerWrites holds an adapter to removing an entry, a task and the
// lock entries of a tool that carry init's marker and that init no longer writes, and to
// updating a marked entry in place.
func checkMiseDropsWhatInitNoLongerWrites(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	stale := "[tools]\n" + marker + "\n\"github:old/tool\" = \"1.0.0\"\n" +
		marker + "\n\"github:golangci/golangci-lint\" = \"0.0.1\"\n\n" +
		marker + "\n[tasks.old]\nrun = \"echo old\"\n\n[tasks.test]\nrun = \"go test ./...\"\n"
	lock := "lockfile_version = 3\n\n[[tools.\"github:old/tool\"]]\nversion = \"1.0.0\"\n\n" +
		"[[tools.\"github:golangci/golangci-lint\"]]\nversion = \"0.0.1\"\n\n[[tools.other]]\nversion = \"2\"\n"
	p := open(t, map[string][]byte{"fixture.go": nil, miseFile: []byte(stale), lockFile: []byte(lock)})
	got := configureGo(t, p)
	for _, gone := range []string{"github:old/tool", "[tasks.old]", "echo old", `"0.0.1"`} {
		if strings.Contains(got[miseFile], gone) || strings.Contains(got[lockFile], gone) {
			t.Errorf("%q is still in\n%s\n%s", gone, got[miseFile], got[lockFile])
		}
	}
	for _, kept := range []string{"[tasks.test]", `run = "go test ./..."`, "[tasks.lint]", `"github:golangci/golangci-lint" = "2.14.0"`} {
		if !strings.Contains(got[miseFile], kept) {
			t.Errorf("%q is missing from\n%s", kept, got[miseFile])
		}
	}
	for _, kept := range []string{"[[tools.other]]", `version = "2.14.0"`} {
		if !strings.Contains(got[lockFile], kept) {
			t.Errorf("%q is missing from\n%s", kept, got[lockFile])
		}
	}
}

// checkMiseKeepsAnEntryWithoutItsMarker holds an adapter to leaving an entry the project took
// by deleting its marker, in the manifest and in the lock, and to adding it again nowhere.
func checkMiseKeepsAnEntryWithoutItsMarker(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	own := "[tools]\n\"github:golangci/golangci-lint\" = \"2.0.0\"\n\n[tasks.lint]\nrun = \"echo project lint\"\n"
	lock := "lockfile_version = 3\n\n[[tools.\"github:golangci/golangci-lint\"]]\nversion = \"2.0.0\"\n"
	p := open(t, map[string][]byte{"fixture.go": nil, miseFile: []byte(own), lockFile: []byte(lock)})
	got := configureGo(t, p)
	if strings.Count(got[miseFile], "[tasks.lint]") != 1 || !strings.Contains(got[miseFile], "echo project lint") {
		t.Errorf("init replaced the project's lint task:\n%s", got[miseFile])
	}
	if strings.Count(got[miseFile], `"github:golangci/golangci-lint" =`) != 1 || !strings.Contains(got[miseFile], `"2.0.0"`) {
		t.Errorf("init replaced the project's pin:\n%s", got[miseFile])
	}
	if strings.Count(got[lockFile], `[[tools."github:golangci/golangci-lint"]]`) != 1 || !strings.Contains(got[lockFile], `version = "2.0.0"`) {
		t.Errorf("init replaced the project's lock entry:\n%s", got[lockFile])
	}
}

// checkMiseRefusesWhatIsNotTOML holds an adapter to leaving a mise.toml or mise.lock that
// holds no TOML as it is, and to saying so.
func checkMiseRefusesWhatIsNotTOML(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	for name, tc := range map[string]struct{ file, contents string }{
		"manifest": {miseFile, "[tools\nnode = \"24\"\n"},
		"lock":     {lockFile, "not a lock\n"},
		"no value": {miseFile, "[tools]\nnode\n"},
		// Each of these has every line shaped like a header or a key with a value, so only a
		// parser finds what is wrong.
		"an unclosed string":    {miseFile, "[tools]\nnode = \"24\n"},
		"two values":            {miseFile, "[tools]\nnode = 24 25\n"},
		"a table twice":         {miseFile, "[tools]\nnode = \"24\"\n\n[tools]\npnpm = \"10\"\n"},
		"a key twice":           {miseFile, "[env]\nA = \"1\"\nA = \"2\"\n"},
		"a lock with a bad key": {lockFile, "lockfile_version = 3\n\n[[tools.node]]\nversion = \n"},
	} {
		t.Run(name, func(t *testing.T) {
			p := open(t, map[string][]byte{"fixture.go": nil, tc.file: []byte(tc.contents)})
			before := p.snapshot()
			failure := p.Configure(t.Context(), port.Stacks{Go: true})
			assertConfigurationFailure(t, failure, tc.file+" cannot be parsed as TOML")
			assertSnapshot(t, p, before)
		})
	}
}

// checkMiseReadsAStringThatEndsInAQuote holds an adapter to reading a multi-line string whose
// last character is a quote, which ends at the last three quotes of the four, so that the
// project's table after it stays the project's.
func checkMiseReadsAStringThatEndsInAQuote(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	own := "[tasks.build]\ndepends = [\"\"\"a\"\"\"\", \"b\"]\n\n[tasks.lint]\nrun = \"echo project lint\"\n"
	p := open(t, map[string][]byte{"fixture.go": nil, miseFile: []byte(own)})
	got := configureGo(t, p)
	for _, kept := range []string{"[tasks.build]\ndepends = [\"\"\"a\"\"\"\", \"b\"]\n", "run = \"echo project lint\""} {
		if !strings.Contains(got[miseFile], kept) {
			t.Errorf("the project's %q is gone from\n%s", kept, got[miseFile])
		}
	}
	if strings.Count(got[miseFile], "[tasks.lint]") != 1 {
		t.Errorf("init wrote a second lint task:\n%s", got[miseFile])
	}
}

// checkMiseRefusesATableAndAString holds an adapter to refusing a project whose key init
// would write as a table beside the project's own value for it, and to writing nothing.
func checkMiseRefusesATableAndAString(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": nil, miseFile: []byte("[[tasks]]\nlint = \"echo project lint\"\n")})
	before := p.snapshot()
	assertConfigurationFailure(t, p.Configure(t.Context(), port.Stacks{Go: true}), "cannot be parsed as TOML")
	assertSnapshot(t, p, before)
}

// checkMiseRefusesADirectory holds an adapter to refusing a mise.toml that is not a file.
func checkMiseRefusesADirectory(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": nil, miseFile + "/inside": []byte("x")})
	before := p.snapshot()
	assertConfigurationFailure(t, p.Configure(t.Context(), port.Stacks{Go: true}), miseFile)
	assertSnapshot(t, p, before)
}

// fakeMiseFixture is the fake with its mise merge wired, which the contract holds to the
// disk adapter's. The merge is the disk adapter's, run on a scratch project, so that the fake
// imports no adapter. The hook is set by name, as it is the fake's own field.
func fakeMiseFixture(t *testing.T, sources map[string][]byte) fixture {
	t.Helper()
	opened := fakeFixture(t, sources)
	fake := opened.Project.(*porttest.Project)
	if hook := reflect.ValueOf(fake).Elem().FieldByName("MergeMise"); hook.IsValid() {
		hook.Set(reflect.ValueOf(mergeOnDisk(t)))
	}
	return opened
}

// mergeOnDisk merges init's mise files into the project's by running the disk adapter over
// a scratch Go project that holds them.
func mergeOnDisk(t *testing.T) func(existingMise, existingLock, generatedMise, generatedLock []byte) ([]byte, []byte, []string, error) {
	return func(existingMise, existingLock, _, _ []byte) ([]byte, []byte, []string, error) {
		root := t.TempDir()
		files := map[string][]byte{"fixture.go": []byte("package fixture\n"), miseFile: existingMise, lockFile: existingLock}
		for name, data := range files {
			if data == nil {
				continue
			}
			if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
				return nil, nil, nil, err
			}
		}
		t.Chdir(root)
		if failure := (project.Disk{Roles: rolesconfig.Store{}}).Configure(t.Context(), port.Stacks{Go: true}); failure != nil {
			var failed port.Failed
			if errors.As(failure, &failed) {
				return nil, nil, nil, errors.New(failed.Detail)
			}
			return nil, nil, nil, failure
		}
		mise, err := os.ReadFile(filepath.Join(root, miseFile))
		if err != nil {
			return nil, nil, nil, err
		}
		lock, err := os.ReadFile(filepath.Join(root, lockFile))
		return mise, lock, nil, err
	}
}

// checkMiseKeepsValuesOfEveryShape holds an adapter to keeping the project's empty and
// nested values, arrays of tables, and values of every type in mise.toml and mise.lock.
func checkMiseKeepsValuesOfEveryShape(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	own := "empty = {}\nnone = []\nlist = [1, 2]\n\n[env]\nA = \"1\"\nB = 2\nC = true\nD = 1.5\n\n" +
		"[tasks.test.env]\nX = \"y\"\n\n[tasks.empty]\n"
	lock := "lockfile_version = 3\n\n[[tools.node]]\nversion = \"24.1.0\"\n\n[[tools.node]]\nversion = \"22.1.0\"\n\n[tools.other]\nlist = [\"a\"]\n"
	p := open(t, map[string][]byte{"fixture.go": nil, miseFile: []byte(own), lockFile: []byte(lock)})
	got := configureGo(t, p)
	for _, kept := range []string{"empty = {}", "none = []", "list = [1, 2]", "B = 2", "C = true", "D = 1.5", "[tasks.test.env]", "[tasks.empty]"} {
		if !strings.Contains(got[miseFile], kept) {
			t.Errorf("the project's %q is gone from\n%s", kept, got[miseFile])
		}
	}
	if !strings.Contains(got[lockFile], "[[tools.node]]\nversion = \"24.1.0\"\n\n[[tools.node]]\nversion = \"22.1.0\"\n") {
		t.Errorf("the project's lock entries were changed:\n%s", got[lockFile])
	}
}
