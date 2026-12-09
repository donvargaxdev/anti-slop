package projectcontract

import (
	"strings"
	"testing"
)

const (
	floorsFile  = "itos-cc.yaml"
	ownedMarker = "anti-slop init: managed by init, which updates it on a later run. Delete this line to make it yours."
)

// checkFloorsMergeIntoTheProjectsFile holds an adapter to merging init's coverage floors
// into the itos-cc.yaml a project has: the project's settings stay, init's own entry
// follows the roles, and a file init did not write is merged into, not refused.
func checkFloorsMergeIntoTheProjectsFile(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	const own = "coverage:\n  scenario_command: go test ./features\n  floors:\n    - paths: [\"cmd/**\"]\n      floor: 50\n"
	p := open(t, map[string][]byte{
		"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil, "b/b.go": nil,
		floorsFile: []byte(own),
	})
	run := func(roles ...string) string {
		t.Helper()
		if failure := initRoles(t, p, roles...); failure != nil {
			t.Fatalf("init %v: %v", roles, failure)
		}
		return p.snapshot().files[floorsFile]
	}
	if got := run(); got != own {
		t.Errorf("init without roles changed the project's file to %q", got)
	}
	first := run("features:a=a")
	for _, want := range []string{"scenario_command: go test ./features", `paths: ["cmd/**"]`, "floor: 50", `"a"`, "floor: 80"} {
		if !strings.Contains(first, want) {
			t.Errorf("after init with a role the file is %q, want %q kept or added", first, want)
		}
	}
	if again := run("features:a=a"); again != first {
		t.Errorf("the same roles rewrote the file as %q, want %q", again, first)
	}
	second := run("features:b=b")
	if strings.Count(second, "anti-slop init:") != 1 || !strings.Contains(second, `"a"`) || !strings.Contains(second, `"b"`) {
		t.Errorf("after a second role the file is %q, want init's one floor entry over a and b", second)
	}
	if !strings.Contains(second, "scenario_command: go test ./features") || !strings.Contains(second, "floor: 50") {
		t.Errorf("after a second role the file is %q, want the project's settings kept", second)
	}
}

// checkFloorsDropWithTheRoles holds an adapter to removing the entry init wrote once the
// project declares no role, and the keys it leaves empty, and to keeping the rest.
func checkFloorsDropWithTheRoles(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	const entry = "coverage:\n  floors:\n    # " + ownedMarker + "\n    - paths: [\"a\"]\n      floor: 80\n"
	for name, tc := range map[string]struct{ existing, want string }{
		"only init's": {entry, "{}\n"},
		"with a setting": {
			"coverage:\n  scenario_command: go test ./features\n" + strings.TrimPrefix(entry, "coverage:\n"),
			"coverage:\n  scenario_command: go test ./features\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := open(t, map[string][]byte{
				"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil, floorsFile: []byte(tc.existing),
			})
			if failure := initRoles(t, p); failure != nil {
				t.Fatal(failure)
			}
			if got := p.snapshot().files[floorsFile]; got != tc.want {
				t.Errorf("the file is %q, want %q", got, tc.want)
			}
		})
	}
}

// checkFloorsFollowTheGoMod holds an adapter to leaving itos-cc.yaml alone in a project
// without a go.mod, which has no coverage check to hold the floors.
func checkFloorsFollowTheGoMod(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	with := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil})
	if failure := initRoles(t, with, "features:a=a"); failure != nil {
		t.Fatal(failure)
	}
	if got := with.snapshot().files[floorsFile]; !strings.Contains(got, "floor: 80") {
		t.Errorf("a project with a go.mod got the floors file %q", got)
	}
	without := open(t, map[string][]byte{"a/a.go": nil})
	if failure := initRoles(t, without, "features:a=a"); failure != nil {
		t.Fatal(failure)
	}
	if got, ok := without.snapshot().files[floorsFile]; ok {
		t.Errorf("a project without a go.mod got the floors file %q", got)
	}
}
