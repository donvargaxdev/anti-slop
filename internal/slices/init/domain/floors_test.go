package domain

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	roles "github.com/donvargaxdev/anti-slop/internal/engine/roles/domain"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// The floors are read by field name, as the import rules tests read theirs.
func floorsOf(t *testing.T, stacks port.Stacks) (int, [][2]any, bool) {
	t.Helper()
	field := reflect.ValueOf(stacks).FieldByName("Floors")
	if !field.IsValid() {
		t.Fatal("port.Stacks has no Floors field for the coverage floors")
	}
	if field.IsNil() {
		return 0, nil, false
	}
	floors := field.Elem()
	var groups [][2]any
	list := floors.FieldByName("Groups")
	for i := range list.Len() {
		group := list.Index(i)
		groups = append(groups, [2]any{group.FieldByName("Name").String(), group.FieldByName("Patterns").Interface().([]string)})
	}
	return int(floors.FieldByName("Percent").Int()), groups, true
}

func reportedFloors(t *testing.T, report Report) bool {
	t.Helper()
	field := reflect.ValueOf(report).FieldByName("Floors")
	if !field.IsValid() {
		t.Fatal("Report has no Floors field")
	}
	return field.Bool()
}

func TestRunGivesAGoModuleCoverageFloorsFromItsRoles(t *testing.T) {
	files := goProject(nil)
	files.Files["internal/billing/b.go"] = []byte("package b\n")
	report, failure := Run(t.Context(), files, Request{Roles: []string{"cmd=a", "slices:billing=internal/billing/**", "domain=core/**,."}})
	if failure != nil {
		t.Fatal(failure)
	}
	percent, groups, present := floorsOf(t, files.Stacks)
	want := [][2]any{
		{"slice-billing", []string{`^internal/billing(/([^/]+/)*` + notGo + `)?$`}},
		{"role-domain", []string{`^core(/([^/]+/)*` + notGo + `)?$`, `^[^/]+\.go$`}},
		{"role-cmd", []string{`^a$`}},
	}
	if !present || percent != 80 || !reflect.DeepEqual(groups, want) {
		t.Errorf("Run configured the floors %v at %d%%, want %v at 80%%", groups, percent, want)
	}
	if !reportedFloors(t, report) {
		t.Error("Run did not report the floors of a package with a role")
	}
}

func TestRunReportsNoFloorsUntilARoleNamesAPackage(t *testing.T) {
	for name, roles := range map[string][]string{"no role": nil, "a role naming no package": {"domain=nothing"}} {
		files := goProject(nil)
		report, failure := Run(t.Context(), files, Request{Roles: roles})
		if failure != nil {
			t.Fatalf("%s: %v", name, failure)
		}
		if _, _, present := floorsOf(t, files.Stacks); !present {
			t.Errorf("%s: a project with a go.mod got no floors to report with", name)
		}
		if reportedFloors(t, report) {
			t.Errorf("%s: Run reported floors", name)
		}
	}
}

func TestRunGivesAProjectWithoutAGoModNoFloors(t *testing.T) {
	files := goProject(nil)
	delete(files.Files, "go.mod")
	report, failure := Run(t.Context(), files, Request{Roles: []string{"domain=a"}})
	if failure != nil {
		t.Fatal(failure)
	}
	if _, _, present := floorsOf(t, files.Stacks); present || reportedFloors(t, report) {
		t.Error("a project without a go.mod got floors")
	}
}

// patternOf is the pattern the floors hold for one glob.
func patternOf(t *testing.T, glob string) string {
	t.Helper()
	files := goProject(nil)
	if _, failure := Run(t.Context(), files, Request{Roles: []string{"cmd=" + glob}}); failure != nil {
		t.Fatalf("%q: %v", glob, failure)
	}
	_, groups, _ := floorsOf(t, files.Stacks)
	return groups[0][1].([]string)[0]
}

// notGo is a name of any length that does not end in ".go", the way a pattern
// writes it so that it never matches a file.
const notGo = `([^/]*[^/o]|[^/]*[^/g]o|[^/]*[^/.]go|o|go)`

func TestFloorPatternsWriteEachGlobAsARegularExpression(t *testing.T) {
	for glob, want := range map[string]string{
		"internal/billing":     `^internal/billing$`,
		"internal/*":           `^internal/` + notGo + `$`,
		"internal/b?lling":     `^internal/b[^/]lling$`,
		"a/**":                 `^a(/([^/]+/)*` + notGo + `)?$`,
		"**":                   `^([^/]+\.go|([^/]+/)*` + notGo + `)$`,
		"**/c":                 `^([^/]+/)*c$`,
		"a/**/c":               `^a/([^/]+/)*c$`,
		"a.b/c+d":              `^a\.b/c\+d$`,
		"x/**/y/**":            `^x/([^/]+/)*y(/([^/]+/)*` + notGo + `)?$`,
		".":                    `^[^/]+\.go$`,
		"internal/*/model":     `^internal/[^/]*/model$`,
		"a/**/**":              `^a(/([^/]+/)*` + notGo + `)?$`,
		"cmd/**/main-*_x.v1.2": `^cmd/([^/]+/)*main-[^/]*_x\.v1\.2$`,
		"a*go":                 `^(a|a[^/]*[^/.])go$`,
		"?":                    `^([^/o]|o)$`,
		"*.go":                 `^[^/]*\.go$`,
	} {
		if got := patternOf(t, glob); got != want {
			t.Errorf("the pattern of %q is %s, want %s", glob, got, want)
		}
	}
}

// The pattern of a glob matches the directories the roles say the glob names,
// and no other, so a floor lands on the packages the roles name.
func TestFloorPatternsMatchTheDirectoriesTheGlobNames(t *testing.T) {
	dirs := []string{
		"a", "a/b", "a/b/c", "ab", "a1", "ax/y", "a/b/c/d", "internal", "internal/billing",
		"internal/billing/ledger", "internal/a.b", "internal/aXb", "x/y/c", "x/c", "c", "y", "cmd/tool", "cmd/tool/sub",
	}
	for _, glob := range []string{
		"a", "a/**", "a/**/**", "**/**", "a/*", "a?", "*", "**", "a/**/c", "a/**/b", "a*/y", "nothing/**", "**/c", "x/**/c",
		"internal/*", "internal/billing/**", "internal/a.b", "cmd/**", "**/y", "a/b/c",
		"a*/**", "*/**", "**/*/**", "x/**/a*/**",
	} {
		pattern := regexp.MustCompile(patternOf(t, glob))
		for _, dir := range dirs {
			if got, want := pattern.MatchString(dir), roles.Match(glob, dir); got != want {
				t.Errorf("pattern %s of glob %q on %q = %v, want %v", pattern, glob, dir, got, want)
			}
		}
	}
}

// The coverage tool matches an override against each file's path as well as each
// package's, so a pattern that matched a file would hold that file to the floor
// alone. No pattern matches the path of a file, whatever its directory and its
// wildcards; the files of the root are the packages "." and "**" name.
func TestFloorPatternsNeverMatchTheFilesOfAPackage(t *testing.T) {
	files := []string{
		"x.go", "a/x.go", "a/b/x.go", "internal/x.go", "internal/billing/x.go", "internal/billing/ledger/x.go", "cmd/main.go",
		"a/go.go", "a/ago.go", "a/b.go", "a/.go", "a/o.go", "a/g.o.go", "a/b/.go", "a/b/go.go",
		"ab.go", "x/ab.go", "x/y/ab.go", "a/b/c.go",
	}
	for _, glob := range []string{
		"a", "a/**", "**/**", "a/*", "a?", "*", "**", "a/**/c", "a*/y", "internal/*", "internal/billing/**", "**/y", "?", "??",
		"*go", "*o", "a*go", "a?o", "internal/b?lling", "go", "o", "a/g*", "a/go*", "x/**/*", "a/*/*", "a/**/*",
		"a*/**", "*/**", "**/*/**", "a/*/**", "x/**/a*/**", "?/**",
	} {
		pattern := regexp.MustCompile(patternOf(t, glob))
		for _, file := range files {
			// The files of the root are packages of their own, and "**" names the root.
			if (glob == "**" || glob == "**/**") && !strings.Contains(file, "/") {
				continue
			}
			if pattern.MatchString(file) {
				t.Errorf("pattern %s of glob %q matches the file %q", pattern, glob, file)
			}
		}
	}
}

func TestFloorPatternOfTheRootNamesTheFilesOfTheRoot(t *testing.T) {
	pattern := regexp.MustCompile(patternOf(t, "."))
	for file, want := range map[string]bool{"main.go": true, "a_test.go": true, "a/main.go": false, "main.txt": false, "": false} {
		if got := pattern.MatchString(file); got != want {
			t.Errorf("the root pattern on %q = %v, want %v", file, got, want)
		}
	}
}
