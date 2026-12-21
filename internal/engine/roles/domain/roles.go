// Package domain holds the role declarations the layer and coverage checks
// read: which Go package directories are core, features, adapters or entry,
// and which feature owns each. Nothing is guessed from a directory's name; a
// role is whatever the project's configuration, or an init flag, declares.
//
// Import rules: each package's role comes from its path and anti-slop.yaml, from which
// `anti-slop init` writes .anti-slop/go-arch-lint.yml, the rules depguard cannot
// hold (a feature never imports an adapter, core imports no third-party package the file
// does not name), beside .golangci.yml. Check them with
// `mise exec -- go-arch-lint check --arch-file .anti-slop/go-arch-lint.yml --project-path .`.
// Start in layers.go for the policy, roles.go for the declaration and imports.go for the
// import paths core may use. TypeScript roles are the `typescript` key of the same file, and
// boundaries.go turns them and the project's package.json files into the restrictions init writes
// to oxlintrc.json.
package domain

import (
	"fmt"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"maps"
	"slices"
	"strings"
)

// The role names. A package has the first one, in the order the configuration
// lists them, whose paths name it.
const (
	Core     = "core"
	Features = "features"
	Adapters = "adapters"
	Entry    = "entry"
)

// Names is every role name, in the order generated configuration lists them.
var Names = []string{Core, Features, Adapters, Entry}

// former maps the names the format used before to the ones it uses now: domain
// is core, slices is features and cmd is entry. A file or a flag may still use
// them, and what init writes back uses the new ones.
var former = map[string]string{"domain": Core, "slices": Features, "cmd": Entry}

// Canonical is the current name for name, which is name itself unless it is a
// former one.
func Canonical(name string) string {
	if current, ok := former[name]; ok {
		return current
	}
	return name
}

// known is whether name is a role name, a current or a former one.
func known(name string) bool {
	return slices.Contains(Names, Canonical(name))
}

// Assignment is what a package's directory has: its role, "" for none, and
// the feature that owns it, "" for none.
type Assignment struct {
	Role  string
	Slice string
}

// Assign gives the package directory dir its role and its feature. The role is
// the first listed one with a path that names dir. A package in a feature that
// no listed role names has the role features. The feature is the first listed
// one with a path that names dir.
func Assign(c port.Config, dir string) Assignment {
	d := declarationOf(c.Go)
	var a Assignment
	for _, role := range d.Roles {
		if anyMatch(role.Paths, dir) {
			a.Role = Canonical(role.Name)
			break
		}
	}
	for _, feature := range d.Slices {
		if anyMatch(feature.Paths, dir) {
			a.Slice = feature.Name
			break
		}
	}
	if a.Role == "" && a.Slice != "" {
		a.Role = Features
	}
	return a
}

func anyMatch(globs []string, dir string) bool {
	return slices.ContainsFunc(globs, func(glob string) bool { return Match(glob, dir) })
}

// declarationOf is what g declares, in the shape every language's declaration has.
func declarationOf(g port.Go) port.TypeScript {
	return port.TypeScript{Roles: g.Roles, Slices: g.Slices, CoreImports: g.CoreImports, CoreTestImports: g.CoreTestImports}
}

// Validate is every problem of c, each named by the path of its key from the
// top, or none.
func Validate(c port.Config) []string {
	var problems []string
	if c.Version != port.Version {
		problems = append(problems, fmt.Sprintf("version: %d is not a version this tool reads; it reads %d", c.Version, port.Version))
	}
	problems = append(problems, validateDeclaration("go", declarationOf(c.Go), checkImports)...)
	problems = append(problems, validateDeclaration("typescript", c.TypeScript, checkPackages)...)
	return append(problems, checkDocCaps(c.DocCaps)...)
}

// validateDeclaration is every problem of the declaration d under the key language, with
// imports judging the lists of allowed packages.
func validateDeclaration(language string, d port.TypeScript, imports func(key string, paths []string) []string) []string {
	var problems []string
	seen := map[string]bool{}
	for i, role := range d.Roles {
		key := fmt.Sprintf("%s.roles[%d]", language, i)
		switch {
		case !known(role.Name):
			problems = append(problems, fmt.Sprintf("%s.name: %q is not one of %s", key, role.Name, strings.Join(Names, ", ")))
		case seen[Canonical(role.Name)]:
			problems = append(problems, fmt.Sprintf("%s.name: %q is listed twice", key, role.Name))
		}
		seen[Canonical(role.Name)] = true
		problems = append(problems, checkPaths(key, role.Paths)...)
	}
	seen = map[string]bool{}
	for i, feature := range d.Slices {
		key := fmt.Sprintf("%s.features[%d]", language, i)
		switch {
		case !validName(feature.Name):
			problems = append(problems, fmt.Sprintf("%s.name: %q is not a name of letters, digits, - and _", key, feature.Name))
		case seen[feature.Name]:
			problems = append(problems, fmt.Sprintf("%s.name: %q is listed twice", key, feature.Name))
		}
		seen[feature.Name] = true
		problems = append(problems, checkPaths(key, feature.Paths)...)
	}
	problems = append(problems, imports(language+".core_imports", d.CoreImports)...)
	return append(problems, imports(language+".core_test_imports", d.CoreTestImports)...)
}

func checkPaths(key string, paths []string) []string {
	if len(paths) == 0 {
		return []string{key + ".paths: lists no glob"}
	}
	var problems []string
	for i, glob := range paths {
		if why := CheckGlob(glob); why != "" {
			problems = append(problems, fmt.Sprintf("%s.paths[%d]: %s", key, i, why))
		}
	}
	return problems
}

func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !letter && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// ParseFlags reads the --roles values, each "role=glob,glob", or
// "features:name=glob,glob" for a feature and the globs it owns. The former role
// names domain, cmd and slices read as core, entry and features. A role or
// feature given twice has its globs joined. The result lists roles in the order
// of Names and features in the order they first appear. Every problem is
// returned at once.
func ParseFlags(values []string) (port.Go, []string) {
	var declared port.Go
	var problems []string
	roles := map[string][]string{}
	for _, value := range values {
		key, list, found := strings.Cut(value, "=")
		if !found {
			problems = append(problems, fmt.Sprintf("--roles %q: write it as role=glob[,glob...]", value))
			continue
		}
		name, owner, owned := strings.Cut(key, ":")
		name = Canonical(name)
		globs, bad := splitGlobs(list)
		for _, why := range bad {
			problems = append(problems, fmt.Sprintf("--roles %q: %s", value, why))
		}
		switch {
		case !slices.Contains(Names, name):
			problems = append(problems, fmt.Sprintf("--roles %q: %q is not one of %s", value, key, strings.Join(Names, ", ")))
		case owned && name != Features:
			problems = append(problems, fmt.Sprintf("--roles %q: only features takes a feature name, as features:name", value))
		case owned && !validName(owner):
			problems = append(problems, fmt.Sprintf("--roles %q: %q is not a name of letters, digits, - and _", value, owner))
		case owned:
			declared.Slices = addFeature(declared.Slices, owner, globs)
		default:
			roles[name] = appendNew(roles[name], globs)
		}
	}
	for _, name := range Names {
		if paths, ok := roles[name]; ok {
			declared.Roles = append(declared.Roles, port.Role{Name: name, Paths: paths})
		}
	}
	return declared, problems
}

func splitGlobs(list string) ([]string, []string) {
	var globs, problems []string
	for glob := range strings.SplitSeq(list, ",") {
		if why := CheckGlob(glob); why != "" {
			problems = append(problems, why)
		} else {
			globs = append(globs, glob)
		}
	}
	return globs, problems
}

func addFeature(list []port.Slice, name string, globs []string) []port.Slice {
	for i := range list {
		if list[i].Name == name {
			list[i].Paths = appendNew(list[i].Paths, globs)
			return list
		}
	}
	return append(list, port.Slice{Name: name, Paths: appendNew(nil, globs)})
}

func appendNew(list, globs []string) []string {
	for _, glob := range globs {
		if !slices.Contains(list, glob) {
			list = append(list, glob)
		}
	}
	return list
}

// Merge is the configuration after init: base, whatever the project already
// has, with module set when one was detected and declared laid over it. A
// declared role or feature replaces the globs of the one base has under its
// name; one base lacks is added after the others; what declared does not name
// stays as base has it. Roles come out under their current names, so a base
// that used a former one is not Equal to the result and is written again. A
// zero base gives a new configuration. What base says about TypeScript is kept as
// it is.
func Merge(base port.Config, module string, declared port.Go) port.Config {
	merged := port.Config{Version: port.Version, Go: port.Go{Module: base.Go.Module}}
	if module != "" {
		merged.Go.Module = module
	}
	d := mergeDeclaration(declarationOf(base.Go), declarationOf(declared))
	merged.Go.Roles, merged.Go.Slices, merged.Go.CoreImports, merged.Go.CoreTestImports = d.Roles, d.Slices, d.CoreImports, d.CoreTestImports
	merged.TypeScript = mergeDeclaration(base.TypeScript, port.TypeScript{})
	merged.DocCaps = maps.Clone(base.DocCaps)
	if merged.DocCaps == nil {
		merged.DocCaps = DefaultDocCaps()
	}
	return merged
}

// MergeTypeScript is base with the roles and features that declared names laid over its
// TypeScript, as Merge lays them over Go's. Only the roles and features of declared are read,
// since the flags that carry them are one syntax for every language.
func MergeTypeScript(base port.Config, declared port.Go) port.Config {
	merged := Merge(base, "", port.Go{})
	merged.TypeScript = mergeDeclaration(base.TypeScript, declarationOf(declared))
	return merged
}

// mergeDeclaration is base with the roles and features of declared laid over it, the way
// Merge describes, and base's allowed packages. Roles come out under their current names.
func mergeDeclaration(base, declared port.TypeScript) port.TypeScript {
	merged := port.TypeScript{
		CoreImports:     slices.Clone(base.CoreImports),
		CoreTestImports: slices.Clone(base.CoreTestImports),
	}
	for _, role := range base.Roles {
		merged.Roles = append(merged.Roles, port.Role{Name: Canonical(role.Name), Paths: role.Paths})
	}
	for _, role := range declared.Roles {
		name := Canonical(role.Name)
		at := slices.IndexFunc(merged.Roles, func(r port.Role) bool { return r.Name == name })
		if at < 0 {
			merged.Roles = append(merged.Roles, port.Role{Name: name, Paths: role.Paths})
		} else {
			merged.Roles[at].Paths = role.Paths
		}
	}
	merged.Slices = slices.Clone(base.Slices)
	for _, feature := range declared.Slices {
		at := slices.IndexFunc(merged.Slices, func(f port.Slice) bool { return f.Name == feature.Name })
		if at < 0 {
			merged.Slices = append(merged.Slices, feature)
		} else {
			merged.Slices[at].Paths = feature.Paths
		}
	}
	return merged
}

// Equal is whether a and b say the same, in the same names.
func Equal(a, b port.Config) bool {
	return a.Version == b.Version && a.Go.Module == b.Go.Module && a.Renamed == b.Renamed &&
		(a.DocCaps == nil) == (b.DocCaps == nil) && maps.Equal(a.DocCaps, b.DocCaps) &&
		equalDeclarations(declarationOf(a.Go), declarationOf(b.Go)) &&
		equalDeclarations(a.TypeScript, b.TypeScript)
}

func equalDeclarations(a, b port.TypeScript) bool {
	return slices.Equal(a.CoreImports, b.CoreImports) &&
		slices.Equal(a.CoreTestImports, b.CoreTestImports) &&
		slices.EqualFunc(a.Roles, b.Roles, func(x, y port.Role) bool {
			return x.Name == y.Name && slices.Equal(x.Paths, y.Paths)
		}) &&
		slices.EqualFunc(a.Slices, b.Slices, func(x, y port.Slice) bool {
			return x.Name == y.Name && slices.Equal(x.Paths, y.Paths)
		})
}

// Declared is whether any role or feature is declared. Until one is, the
// role-based rules only report.
func Declared(c port.Config) bool {
	return len(c.Go.Roles) > 0 || len(c.Go.Slices) > 0
}

// DeclaredTypeScript is whether any TypeScript role or feature is declared. Until one is,
// there are no import boundaries.
func DeclaredTypeScript(c port.Config) bool {
	return len(c.TypeScript.Roles) > 0 || len(c.TypeScript.Slices) > 0
}
