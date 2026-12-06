package projectcontract

import (
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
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
