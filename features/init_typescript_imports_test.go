package features

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
)

// importCase is one import of the table in issue #155: the file that writes it, the specifier it
// writes and whether the generated configuration reports it.
type importCase struct {
	file, spec string
	reported   bool
	why        string
}

var importTable = []importCase{
	// Rule 1: a feature reaches core through its port, never an adapter.
	{"apps/api/src/routes/x/handler.ts", "@app/core", false, "API route x imports a port from core"},
	{"apps/api/src/routes/x/handler.ts", "@app/core/ports", false, "a subpath of core"},
	{"apps/api/src/routes/x/handler.ts", "hono", false, "a feature may import a framework"},
	{"apps/api/src/routes/x/handler.ts", "./local", false, "a file of its own folder"},
	{"apps/api/src/routes/x/handler.ts", "../../store", true, "API route x imports an adapter by a relative path"},
	{"apps/api/src/routes/x/handler.ts", "../../store/db", true, "a file of that adapter"},
	{"apps/api/src/routes/x/deep/handler.ts", "../../../store", true, "from a nested folder of the route"},
	{"apps/api/src/routes/x/deep/handler.ts", "../handler", false, "a parent import within the same feature and package"},
	{"apps/web/src/routes/x/view.tsx", "@app/api-client", true, "web route x imports an adapter package"},
	{"apps/web/src/routes/x/view.tsx", "@app/api-client/fetch", true, "a subpath of that package"},
	{"apps/web/src/routes/x/view.tsx", "@app/core", false, "web route x imports core"},
	{"apps/web/src/routes/x/view.tsx", "react", false, "a feature may import a UI framework"},
	{"apps/web/src/routes/x/deep/view.tsx", "../view", false, "a parent import within the same feature and package"},
	// Rule 3: features do not import each other.
	{"apps/web/src/routes/x/view.tsx", "../y/view", true, "web route x imports route y"},
	{"apps/api/src/routes/x/handler.ts", "../y/handler", true, "API route x imports route y"},
	// Rule 4: only entry wires adapters, and nothing imports entry but entry.
	{"apps/api/src/store/db.ts", "@app/core", false, "an adapter imports core"},
	{"packages/api-client/src/client.ts", "@app/core", false, "an adapter package imports core"},
	{"apps/api/src/store/db.ts", "./other", false, "an adapter imports its own folder"},
	{"apps/api/src/store/db.ts", "../server", true, "an adapter imports entry"},
	{"apps/api/src/routes/x/handler.ts", "../../server", true, "a feature imports entry"},
	{"apps/api/src/server.ts", "./store", false, "entry wires an adapter"},
	{"apps/api/src/server.ts", "./store/db", false, "entry wires a file of an adapter"},
	{"apps/api/src/server.ts", "./routes/x/handler", false, "entry wires a feature"},
	{"apps/web/src/main.tsx", "@app/api-client", false, "entry wires an adapter package"},
	// Rule 2: core imports core, the platform, and the packages anti-slop.yaml allows.
	{"packages/core/src/index.ts", "hono", true, "core imports a framework of the API"},
	{"packages/core/src/index.ts", "react", true, "core imports a UI framework"},
	{"packages/core/src/index.ts", "react/jsx-runtime", true, "core imports a subpath of one"},
	{"packages/core/src/index.ts", "@app/api-client", true, "core imports an adapter package"},
	{"packages/core/src/index.ts", "../../api-client/src/client", true, "core imports an adapter by a relative path"},
	{"packages/core/src/index.ts", "zod", false, "core imports an allowed dependency"},
	{"packages/core/src/index.ts", "zod/v4", false, "a subpath of an allowed dependency"},
	{"packages/core/src/index.ts", "@app/core", false, "core imports its own package"},
	{"packages/core/src/index.ts", "node:fs", false, "core imports the platform"},
	{"packages/core/src/index.ts", "./ports", false, "core imports core"},
	{"packages/core/src/index.ts", "fast-check", true, "production core imports a test-only dependency"},
	{"packages/core/src/index.ts", "fast-check/lib", true, "a subpath of a test-only dependency"},
	{"packages/core/src/index.test.ts", "fast-check", false, "a core test imports a test-only dependency"},
	{"packages/core/src/__tests__/index.ts", "fast-check", false, "a file in a core tests folder does too"},
	{"packages/core/src/index.test.ts", "hono", true, "a core test imports a framework"},
	// Rule 5: no relative import into another workspace package, whether the file exists or not.
	{"apps/web/src/routes/x/view.tsx", "../../../../../packages/core/src/ports", true, "web source reaches into core by a relative path"},
	{"apps/web/src/routes/x/view.tsx", "../../../../../packages/core/src/not-yet-written", true, "to a file that does not exist yet"},
	{"apps/web/src/main.tsx", "../../../packages/core/src/ports", true, "from entry"},
	{"apps/web/src/lib/util.ts", "../../../../packages/core/src/ports", true, "from a file no role names"},
	{"apps/web/src/lib/util.ts", "../../../api/src/server", true, "into another app"},
	{"apps/api/src/server.ts", "../../web/src/main", true, "from one entry file into another app"},
	{"apps/web/src/lib/util.ts", "@app/api-client", false, "a package no role names may import any package"},
	{"apps/web/src/lib/util.ts", "../routes/y/view", false, "or any file of its own package"},
}

// moreImportTable are imports the first table's layout leaves to chance: folders of a feature
// deeper than any fixed count, and adapters that import each other or themselves.
var moreImportTable = []importCase{
	{"apps/api/src/routes/x/a/b/c/d/e/deep.ts", "../../../../../../../store", true, "a nested folder of a feature, deeper than any count"},
	{"apps/api/src/routes/x/a/b/c/d/e/deep.ts", "../../../../../../../store/db", true, "a file of the adapter from there"},
	{"apps/api/src/routes/x/a/b/c/d/e/deep.ts", "../../../../../view", false, "a parent import within the same feature from there"},
	{"apps/api/src/store/index.ts", "@app/api-client", true, "one adapter imports another adapter's package"},
	{"apps/api/src/store/index.ts", "../store/db", false, "an adapter imports its own files"},
	{"apps/api/src/store/index.ts", "./db", false, "an adapter imports its own folder"},
	{"packages/api-client/src/client.ts", "./fetch", false, "an adapter package imports its own files"},
	{"packages/api-client/src/client.ts", "@app/core", false, "an adapter package imports core"},
}

// singleFileConfig is a starter project: core, an adapter and entry are single files that sit
// in one folder, and import each other as "./name".
const singleFileConfig = `version: 1
typescript:
  roles:
    - name: core
      paths:
        - src/model.ts
    - name: adapters
      paths:
        - src/my-app.ts
        - src/x/store/**
    - name: entry
      paths:
        - src/main.ts
  features:
    - name: x
      paths:
        - src/x/**
`

var singleFileTable = []importCase{
	{"src/model.ts", "./my-app", true, "core imports an adapter beside it"},
	{"src/model.ts", "./my-app.js", true, "with its extension"},
	{"src/main.ts", "./my-app", false, "entry wires the adapter"},
	{"src/my-app.ts", "./model", false, "an adapter imports core"},
	{"src/my-app.ts", "./main", true, "an adapter imports entry"},
	{"src/my-app.ts", "./x/view", true, "an adapter imports a feature that does not hold it"},
	{"src/x/store/db.ts", "../view", false, "an adapter imports the feature that holds it"},
	{"src/x/store/db.ts", "../../my-app", true, "an adapter imports another adapter"},
}

func TestInitTypeScriptSingleFileRoles(t *testing.T) {
	bin := rolesBinary(t)
	project := typeScriptProject(t, map[string]string{"anti-slop.yaml": singleFileConfig, "src/model.ts": "export {};\n"})
	initOK(t, bin, project)
	config := readOxlint(t, readProjectFile(t, project, "oxlintrc.json"))
	for _, tc := range singleFileTable {
		if got := config.reports(t, tc.file, tc.spec); got != tc.reported {
			t.Errorf("%s importing %q is reported = %v, want %v: %s", tc.file, tc.spec, got, tc.reported, tc.why)
		}
	}
}

func TestInitTypeScriptImportRules(t *testing.T) {
	bin := rolesBinary(t)
	project := typeScriptProject(t, map[string]string{"anti-slop.yaml": layoutConfig, "packages/core/src/ports.ts": "export {};\n"})
	initOK(t, bin, project)
	config := readOxlint(t, readProjectFile(t, project, "oxlintrc.json"))
	if !slices.Equal(config.Extends, []string{".anti-slop/landmines/configs/recommended.json"}) || !slices.Equal(config.IgnorePatterns, []string{".anti-slop/**"}) {
		t.Errorf("the generated configuration lost the landmines extension or the ignores: %+v %+v", config.Extends, config.IgnorePatterns)
	}
	for _, tc := range append(slices.Clone(importTable), moreImportTable...) {
		if got := config.reports(t, tc.file, tc.spec); got != tc.reported {
			t.Errorf("%s importing %q is reported = %v, want %v: %s", tc.file, tc.spec, got, tc.reported, tc.why)
		}
	}
}

// reports is whether the configuration reports file for importing spec, read as Oxlint reads
// it: the last override whose files name the file sets no-restricted-imports, and the import
// is reported when its specifier is a restricted path or matches a group's pattern. This is a
// model of the documented matching, for the ordinary test path, which needs no npm tool; the
// pinned Oxlint is held to the same table in a provisioned workspace.
func (c oxlintConfig) reports(t *testing.T, file, spec string) bool {
	t.Helper()
	var applied *oxlintOverride
	for i, o := range c.Overrides {
		if slices.ContainsFunc(o.Files, func(glob string) bool { return globMatches(glob, file) }) {
			applied = &c.Overrides[i]
		}
	}
	if applied == nil {
		return false
	}
	options := applied.restrictions(t)
	if slices.ContainsFunc(options.Paths, func(p struct{ Name, Message string }) bool { return p.Name == spec }) {
		return true
	}
	for _, pattern := range options.Patterns {
		if slices.ContainsFunc(pattern.Group, func(glob string) bool { return globMatches(glob, spec) }) {
			return true
		}
	}
	return false
}

// globMatches is whether the slash-separated name matches the glob: * and ? stay in one
// segment, a ** segment matches any number of them, and a trailing ** needs at least one.
func globMatches(glob, name string) bool {
	return matchSegments(strings.Split(glob, "/"), strings.Split(name, "/"))
}

func matchSegments(glob, name []string) bool {
	if len(glob) == 0 {
		return len(name) == 0
	}
	if glob[0] == "**" {
		if len(glob) == 1 {
			return len(name) > 0
		}
		for skip := 0; skip <= len(name); skip++ {
			if matchSegments(glob[1:], name[skip:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, err := path.Match(glob[0], name[0])
	return err == nil && ok && matchSegments(glob[1:], name[1:])
}

// overlapCase is a declaration the layout of issue #155 does not exercise: roles whose globs
// overlap, wildcard folders that two roles share, and the files a glob names by extension.
type overlapCase struct {
	name   string
	config string
	files  map[string]string
	table  []importCase
}

var overlapCases = []overlapCase{
	{
		name: "a package of a higher-priority role is not the lower role's",
		config: `version: 1
typescript:
  roles:
    - name: core
      paths:
        - packages/core/**
    - name: adapters
      paths:
        - packages/**
`,
		table: []importCase{
			{"packages/core/src/index.ts", "@app/core", false, "core imports its own package though a later glob holds it"},
			{"packages/core/src/index.ts", "@app/core/ports", false, "a subpath of it"},
			{"packages/core/src/index.ts", "@app/api-client", true, "core imports the package the later glob gives to adapters"},
		},
	},
	{
		name: "a core glob of an extension holds its tests",
		config: `version: 1
typescript:
  roles:
    - name: core
      paths:
        - packages/core/src/**/*.ts
        - packages/core/test/__tests__/helper.ts
  core_imports:
    - zod
  core_test_imports:
    - fast-check
`,
		table: []importCase{
			{"packages/core/src/index.ts", "fast-check", true, "production core imports a test-only dependency"},
			{"packages/core/src/index.test.ts", "fast-check", false, "a test of the glob imports it"},
			{"packages/core/src/deep/index.spec.ts", "fast-check", false, "a spec of a nested folder does too"},
			{"packages/core/src/__tests__/index.ts", "fast-check", false, "a file of a tests folder does too"},
			{"packages/core/test/__tests__/helper.ts", "fast-check", false, "a file named in a tests folder does too"},
			{"packages/core/src/index.test.ts", "hono", true, "a test still imports no framework"},
		},
	},
	{
		name: "the root package is a package too",
		config: `version: 1
typescript:
  roles:
    - name: core
      paths:
        - packages/core/**
    - name: entry
      paths:
        - src/**
`,
		table: []importCase{
			{"src/main.ts", "../packages/core/src/index", true, "a file of the root package reaches into a workspace package"},
			{"src/main.ts", "../packages/core/src/not-yet-written", true, "to a file that does not exist yet"},
			{"src/deep/main.ts", "../../packages/core/src/index", true, "from a nested folder of the root package"},
			{"scripts/build.ts", "../packages/core/src/index", true, "from a file of the root package no role names"},
			{"src/main.ts", "@app/core", false, "the root package imports a workspace package by its name"},
			{"src/deep/main.ts", "../main", false, "a parent import within the root package"},
		},
	},
	{
		name: "a core glob that takes one folder holds only that folder's tests",
		config: `version: 1
typescript:
  roles:
    - name: core
      paths:
        - src/*.ts
    - name: adapters
      paths:
        - src/ui/**
  core_test_imports:
    - fast-check
`,
		table: []importCase{
			{"src/index.ts", "react", true, "core imports a UI framework"},
			{"src/index.test.ts", "react", true, "so does a core test"},
			{"src/index.test.ts", "fast-check", false, "a core test imports a test-only dependency"},
			{"src/ui/view.test.ts", "react", false, "a test of the adapter keeps the adapter's role"},
			{"src/ui/__tests__/view.ts", "react", false, "so does a file of the adapter's tests folder"},
		},
	},
	{
		name: "roles that share wildcard folders",
		config: `version: 1
typescript:
  roles:
    - name: core
      paths:
        - packages/*/src/domain/**
    - name: adapters
      paths:
        - packages/*/src/infra/**
`,
		table: []importCase{
			{"packages/core/src/domain/model.ts", "../infra/db", true, "core imports an adapter of its package"},
			{"packages/core/src/domain/deep/model.ts", "../../infra/db", true, "from a nested folder"},
			{"packages/core/src/domain/model.ts", "./other", false, "core imports core"},
			{"packages/core/src/infra/db.ts", "../domain/model", false, "an adapter imports core"},
		},
	},
	{
		name: "entry listed before the roles it wires",
		config: `version: 1
typescript:
  roles:
    - name: entry
      paths:
        - src/main.ts
    - name: adapters
      paths:
        - src/store/**
    - name: features
      paths:
        - src/**
`,
		table: []importCase{
			{"src/main.ts", "./store/db", false, "entry wires an adapter, though a lower role holds its file"},
			{"src/route.ts", "./store/db", true, "a feature does not"},
		},
	},
}

func TestInitTypeScriptOverlappingRoles(t *testing.T) {
	bin := rolesBinary(t)
	for _, tc := range overlapCases {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"anti-slop.yaml": tc.config}
			maps.Copy(files, tc.files)
			project := typeScriptProject(t, files)
			initOK(t, bin, project)
			config := readOxlint(t, readProjectFile(t, project, "oxlintrc.json"))
			for _, c := range tc.table {
				if got := config.reports(t, c.file, c.spec); got != c.reported {
					t.Errorf("%s importing %q is reported = %v, want %v: %s", c.file, c.spec, got, c.reported, c.why)
				}
			}
		})
	}
}
