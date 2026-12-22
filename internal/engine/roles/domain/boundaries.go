package domain

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// nestedFolders is how many folders below the fixed folder of a declared glob a relative
// specifier is written for exactly. A glob such as apps/api/src/routes/x/** holds files in
// apps/api/src/routes/x, in a folder below it and so on, and each folder adds one "../" to the
// specifier that reaches the same file. Static patterns cannot count, so each depth up to this
// one is one pattern, and one more with a "**" segment covers every deeper folder.
const nestedFolders = 4

// ownedFeature is the kind of a component that is one named feature's packages. The other
// kinds are the role names.
const ownedFeature = "feature"

// ParseManifest reads the package.json held in dir, a folder from the project's root with "/"
// and "." for the root itself. A name that no import could write is no name. A dependency whose
// name is not an npm package name is refused, as patterns are built from it.
func ParseManifest(dir string, data []byte) (port.Manifest, error) {
	var file struct {
		Name             string                     `json:"name"`
		Dependencies     map[string]json.RawMessage `json:"dependencies"`
		DevDependencies  map[string]json.RawMessage `json:"devDependencies"`
		PeerDependencies map[string]json.RawMessage `json:"peerDependencies"`
		Optional         map[string]json.RawMessage `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return port.Manifest{}, fmt.Errorf("%s: %w", manifestPath(dir), err)
	}
	manifest := port.Manifest{Dir: dir}
	if ValidPackageName(file.Name) {
		manifest.Name = file.Name
	}
	names := map[string]bool{}
	for _, kind := range []map[string]json.RawMessage{file.Dependencies, file.DevDependencies, file.PeerDependencies, file.Optional} {
		for name := range kind {
			if !ValidPackageName(name) {
				return port.Manifest{}, fmt.Errorf("%s: %q is not an npm package name", manifestPath(dir), name)
			}
			names[name] = true
		}
	}
	manifest.Dependencies = slices.Sorted(maps.Keys(names))
	return manifest, nil
}

func manifestPath(dir string) string {
	if dir == "." {
		return "package.json"
	}
	return dir + "/package.json"
}

// tsComponent is the files of one role, or of one feature, and what it is.
type tsComponent struct {
	name  string
	kind  string
	globs []string
	// owners are the names of the features that hold the folder of an adapter.
	owners []string
}

// describe is how a message names the component.
func (c tsComponent) describe() string {
	if c.kind == ownedFeature {
		return "feature " + strings.TrimPrefix(c.name, featurePrefix)
	}
	return c.kind
}

// components are the declared roles and features by priority, the highest first: a file is in
// the first whose globs name it, as a package has the first listed role. A feature's files come
// before the role features' own, and at the place that role is listed, or last when it is not.
func components(d port.TypeScript) []tsComponent {
	var out []tsComponent
	owned := func() {
		for _, feature := range d.Slices {
			out = append(out, tsComponent{name: featurePrefix + feature.Name, kind: ownedFeature, globs: feature.Paths})
		}
	}
	adapter := func(glob string) tsComponent {
		c := tsComponent{name: "adapters:" + glob, kind: Adapters, globs: []string{glob}}
		for _, feature := range d.Slices {
			if slices.ContainsFunc(feature.Paths, func(own string) bool { return holdsFolder(own, glob) }) {
				c.owners = append(c.owners, featurePrefix+feature.Name)
			}
		}
		return c
	}
	placed := false
	for _, role := range d.Roles {
		name := Canonical(role.Name)
		if name == Features {
			owned()
			placed = true
		}
		if name == Adapters {
			for _, glob := range role.Paths {
				out = append(out, adapter(glob))
			}
			continue
		}
		out = append(out, tsComponent{name: name, kind: name, globs: role.Paths})
	}
	if !placed {
		owned()
	}
	return out
}

// holdsFolder is whether the glob names a whole folder, with no wildcard but a closing "**", that
// is the fixed folder of other or holds it.
func holdsFolder(glob, other string) bool {
	folder := segments(glob)
	if n := len(folder); n > 0 && folder[n-1] == "**" {
		folder = folder[:n-1]
	}
	if len(folder) == 0 || slices.ContainsFunc(folder, func(s string) bool { return strings.ContainsAny(s, "*?") }) || sourceFile(folder[len(folder)-1]) {
		return false
	}
	return within(folder, parse(other).prefix)
}

// refuses is whether files of the component c may not import files of d. Core imports only
// core. A feature, and the features no feature owns, import core and the features no feature
// owns, and never an adapter, entry or another feature. An adapter, each glob of the role being
// one, imports core, its own files and the features that hold its folder, and never another
// adapter, a feature or entry. Entry imports everything.
func (c tsComponent) refuses(d tsComponent) bool {
	switch c.kind {
	case Core:
		return d.kind != Core
	case Features:
		return d.kind == ownedFeature || d.kind == Adapters || d.kind == Entry
	case ownedFeature:
		return d.name != c.name && (d.kind == ownedFeature || d.kind == Adapters || d.kind == Entry)
	case Adapters:
		switch d.kind {
		case Adapters:
			return d.name != c.name
		case ownedFeature:
			return !slices.Contains(c.owners, d.name)
		}
		return d.kind == Features || d.kind == Entry
	}
	return false
}

// Boundaries are the import restrictions of the TypeScript roles c declares, from the lowest
// priority to the highest, over the package.json files of the project. A file's restrictions
// are the last boundary that names it.
//
// A component's files must not import the files, by a relative specifier, or the workspace
// package, by its name, of any component it refuses. Core's files also import no
// dependency of a package.json that typescript.core_imports does not list, and its tests no
// one that neither it nor typescript.core_test_imports lists. Every file also may not reach
// into another workspace package by a relative specifier.
func Boundaries(c port.Config, manifests []port.Manifest) []port.Boundary {
	if !DeclaredTypeScript(c) {
		return nil
	}
	b := builder{manifests: slices.SortedFunc(slices.Values(manifests), func(x, y port.Manifest) int {
		return cmp.Compare(x.Dir, y.Dir)
	}), config: c.TypeScript, all: components(c.TypeScript)}
	out := b.packages()
	for i, comp := range slices.Backward(b.all) {
		out = append(out, b.boundaries(comp, b.restrictsBelow(i))...)
	}
	return out
}

// restrictsBelow is whether a component of lower priority than the i-th holds a restriction, so
// that the i-th must say it holds none for its own files, or they keep that one.
func (b builder) restrictsBelow(i int) bool {
	return slices.ContainsFunc(b.all[i+1:], func(lower tsComponent) bool {
		return lower.kind == Core || len(b.refusals(lower)) > 0
	})
}

type builder struct {
	manifests []port.Manifest
	config    port.TypeScript
	all       []tsComponent
}

// workspace are the manifests of the packages below the root.
func (b builder) workspace() []port.Manifest {
	return slices.DeleteFunc(slices.Clone(b.manifests), func(m port.Manifest) bool { return m.Dir == "." })
}

// packages hold every package to rule 5 alone: the lowest boundaries, which the files that a
// component names leave for their own. The root package's, when the root has a package.json, is
// the lowest of all, and each workspace package's follows it.
func (b builder) packages() []port.Boundary {
	var out []port.Boundary
	for _, m := range b.manifests {
		files, patterns := m.Dir+"/**", b.crossPackage(directory(m.Dir))
		if m.Dir == "." {
			files, patterns = "**", b.fromRoot()
		}
		if len(patterns) > 0 {
			out = append(out, port.Boundary{Files: []string{files}, Restrictions: []port.Restriction{reach(patterns)}})
		}
	}
	return out
}

// hasRoot is whether the project's root holds a package.json, so that the files no workspace
// package holds are the root package's.
func (b builder) hasRoot() bool {
	return slices.ContainsFunc(b.manifests, func(m port.Manifest) bool { return m.Dir == "." })
}

// fromRoot is the patterns of the relative specifiers that reach from the root package into a
// workspace package. The root holds none of them, so crossPackage, which skips the packages a
// folder holds, would name none.
func (b builder) fromRoot() []string {
	var patterns []string
	for _, m := range b.workspace() {
		patterns = appendNew(patterns, relative(directory("."), directory(m.Dir)))
	}
	return patterns
}

func reach(patterns []string) port.Restriction {
	return port.Restriction{
		Message:  "A relative import may not reach into another workspace package. Import it by its package name.",
		Patterns: patterns,
	}
}

// boundaries are the boundaries of the component comp: its files, and for core's tests the
// files that may import more. A component with no restriction still has its files' boundary
// when a lower-priority component's would otherwise apply to them.
func (b builder) boundaries(comp tsComponent, below bool) []port.Boundary {
	restrictions := b.refusals(comp)
	if comp.kind == Core {
		prod := append(slices.Clone(restrictions), b.dependencies(b.config.CoreImports, "core may import only core and the packages typescript.core_imports lists")...)
		tests := append(slices.Clone(restrictions), b.dependencies(append(slices.Clone(b.config.CoreImports), b.config.CoreTestImports...),
			"core's tests may import only core and the packages typescript.core_imports and typescript.core_test_imports list")...)
		out := []port.Boundary{{Files: filesOf(comp.globs), Restrictions: prod}}
		if testFiles := testFilesOf(comp.globs); len(b.config.CoreTestImports) > 0 && len(testFiles) > 0 {
			out = append(out, port.Boundary{Files: testFiles, Restrictions: tests})
		}
		return out
	}
	if len(restrictions) == 0 && !below {
		return nil
	}
	return []port.Boundary{{Files: filesOf(comp.globs), Restrictions: restrictions}}
}

// refusals are the restrictions of comp: one for each component it refuses, and rule 5.
func (b builder) refusals(comp tsComponent) []port.Restriction {
	var out []port.Restriction
	for _, other := range b.all {
		if !comp.refuses(other) {
			continue
		}
		restriction := port.Restriction{Message: fmt.Sprintf("%s may not import %s.", comp.describe(), other.describe())}
		for _, target := range other.globs {
			names, patterns := b.targets(target, other)
			restriction.Names = appendNew(restriction.Names, names)
			restriction.Patterns = appendNew(restriction.Patterns, patterns)
			for _, source := range comp.globs {
				restriction.Patterns = appendNew(restriction.Patterns, relative(parse(source), parse(target)))
			}
		}
		if len(restriction.Names)+len(restriction.Patterns) > 0 {
			out = append(out, restriction)
		}
	}
	var reachInto []string
	for _, source := range comp.globs {
		reachInto = appendNew(reachInto, b.crossPackage(parse(source)))
	}
	if len(reachInto) > 0 {
		out = append(out, reach(reachInto))
	}
	return out
}

// targets are the names of the workspace packages the glob names whole that are the component's,
// not a higher-priority component's, and the patterns of their subpaths. A package an import
// reaches by its name is the one its package.json names.
func (b builder) targets(glob string, of tsComponent) ([]string, []string) {
	var names, patterns []string
	for _, m := range b.workspace() {
		if m.Name != "" && Match(glob, m.Dir) && b.owner(m.Dir).name == of.name {
			names = append(names, m.Name)
			patterns = append(patterns, m.Name+"/**")
		}
	}
	return names, patterns
}

// owner is the component that holds the package in dir: the first by priority that names it.
func (b builder) owner(dir string) tsComponent {
	for _, comp := range b.all {
		if anyMatch(comp.globs, dir) {
			return comp
		}
	}
	return tsComponent{}
}

// crossPackage is the patterns of the relative specifiers that reach from the files of source
// into a workspace package other than the one that holds them. The files of a glob in no package
// are in each package under the glob's folder.
func (b builder) crossPackage(source scope) []string {
	var patterns []string
	for _, from := range b.holders(source) {
		for _, m := range b.workspace() {
			if related(from.prefix, strings.Split(m.Dir, "/")) {
				continue
			}
			patterns = appendNew(patterns, relative(from, directory(m.Dir)))
		}
	}
	return patterns
}

// holders are the folders whose files the glob names: the glob's fixed folder when a package
// holds it, and otherwise the packages under it, or when there are none the glob's own folder, in
// the root package when the root has a package.json.
func (b builder) holders(source scope) []scope {
	for _, m := range slices.Backward(b.workspace()) {
		if within(strings.Split(m.Dir, "/"), source.prefix) {
			return []scope{source}
		}
	}
	var out []scope
	for _, m := range b.workspace() {
		if within(source.prefix, strings.Split(m.Dir, "/")) {
			out = append(out, directory(m.Dir))
		}
	}
	if len(out) == 0 && b.hasRoot() {
		return []scope{source}
	}
	return out
}

// related is whether one of the folders, written as segments, is the other or holds it.
func related(a, b []string) bool {
	return within(a, b) || within(b, a)
}

// within is whether the folder inner is the folder outer or is below it.
func within(outer, inner []string) bool {
	return len(inner) >= len(outer) && slices.Equal(outer, inner[:len(outer)])
}

// dependencies are the restrictions on every package the manifests depend on that allowed does
// not list, and that is not a package of core's own, as names and patterns for their subpaths.
func (b builder) dependencies(allowed []string, message string) []port.Restriction {
	own := map[string]bool{}
	for _, m := range b.workspace() {
		for _, comp := range b.all {
			if comp.kind == Core && anyMatch(comp.globs, m.Dir) {
				own[m.Name] = true
			}
		}
	}
	restriction := port.Restriction{Message: message}
	for _, name := range b.dependencyNames() {
		if own[name] || slices.Contains(allowed, name) {
			continue
		}
		restriction.Names = append(restriction.Names, name)
		restriction.Patterns = append(restriction.Patterns, name+"/**")
	}
	if len(restriction.Names) == 0 {
		return nil
	}
	return []port.Restriction{restriction}
}

// dependencyNames are the names every manifest depends on, sorted and each once.
func (b builder) dependencyNames() []string {
	var names []string
	for _, m := range b.manifests {
		names = append(names, m.Dependencies...)
	}
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

// scope is the folder a glob names and whether it names one file. The files of a glob are in
// its fixed folder, the segments before the first wildcard, or below it.
type scope struct {
	prefix []string
	// segments are the segments of the glob.
	segments []string
	// file is whether the glob names one file, as apps/api/src/server.ts does.
	file bool
}

func parse(glob string) scope {
	segments := segments(glob)
	s := scope{segments: segments}
	for _, segment := range segments {
		if strings.ContainsAny(segment, "*?") {
			break
		}
		s.prefix = append(s.prefix, segment)
	}
	if len(s.prefix) == len(segments) && len(segments) > 0 && sourceFile(segments[len(segments)-1]) {
		s.prefix, s.file = segments[:len(segments)-1], true
	}
	return s
}

// directory is the scope of a folder written as a glob that holds no wildcard.
func directory(dir string) scope {
	s := scope{segments: segments(dir)}
	s.prefix = s.segments
	return s
}

// sourceExtensions are the extensions of the files that import and are imported.
var sourceExtensions = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}

// sourceFile is whether a path segment names a source file.
func sourceFile(segment string) bool {
	return slices.ContainsFunc(sourceExtensions, func(ext string) bool {
		return strings.HasSuffix(segment, ext) && len(segment) > len(ext)
	})
}

// relative are the patterns of the relative specifiers that name the files of target from the
// files of source: at each depth up to nestedFolders below source's fixed folder, and with a "**"
// segment past it, so that no folder is left out. A target in source's own folder or inside it is
// written "./name", which a matcher may read with or without its "./", so its patterns lead with
// "**/", which matches both.
func relative(source, target scope) []string {
	// The folders both globs name the same way, a wildcard folder such as packages/*/src among
	// them, are the same folder for a file of one and a file of the other.
	folder := source.segments
	if source.file {
		folder = folder[:len(folder)-1]
	}
	common := 0
	for common < len(folder) && common < len(target.segments) &&
		folder[common] == target.segments[common] && folder[common] != "**" {
		common++
	}
	fixed := 0
	for common+fixed < len(folder) && !strings.ContainsAny(folder[common+fixed], "*?") {
		fixed++
	}
	rest := target.segments[common:]
	for len(rest) > 0 && rest[len(rest)-1] == "**" {
		rest = rest[:len(rest)-1]
	}
	if len(rest) == 0 {
		return nil
	}
	last := rest[len(rest)-1]
	var tails []string
	if sourceFile(last) {
		stem := last[:strings.LastIndex(last, ".")]
		stemPath := strings.Join(append(slices.Clone(rest[:len(rest)-1]), stem), "/")
		tails = []string{stemPath, stemPath + ".*"}
	} else {
		path := strings.Join(rest, "/")
		tails = []string{path, path + "/**"}
	}
	var out []string
	ups := fixed
	if ups == 0 {
		for _, tail := range tails {
			out = append(out, "**/"+tail)
		}
		return out
	}
	for depth := range nestedFolders + 1 {
		if depth > 0 && source.file {
			break
		}
		for _, tail := range tails {
			out = append(out, strings.Repeat("../", ups+depth)+tail)
		}
	}
	if !source.file {
		for _, tail := range tails {
			out = append(out, strings.Repeat("../", ups+nestedFolders+1)+"**/"+tail)
		}
	}
	return out
}

// filesOf are the globs of a boundary's files for the globs a role declares. A glob that names
// a folder holds the files below it.
func filesOf(globs []string) []string {
	var out []string
	for _, glob := range globs {
		segments := segments(glob)
		switch {
		case len(segments) == 0:
			out = appendNew(out, []string{"**"})
		case segments[len(segments)-1] == "**" || sourceFile(segments[len(segments)-1]):
			out = appendNew(out, []string{glob})
		default:
			out = appendNew(out, []string{glob, glob + "/**"})
		}
	}
	return out
}

// testSuffixes are the globs, below a folder, of the files a test holds.
var testSuffixes = []string{"**/*.test.*", "**/*.spec.*", "**/" + testFolder + "/**"}

// testFolder is the folder name that holds tests.
const testFolder = "__tests__"

// testFilesOf are the globs of the test files among the files the globs name.
func testFilesOf(globs []string) []string {
	var out []string
	for _, glob := range globs {
		segments := segments(glob)
		n := len(segments)
		if n > 0 && sourceFile(segments[n-1]) {
			base := segments[n-1]
			dir := segments[:n-1]
			switch {
			case strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") || slices.Contains(dir, testFolder):
				out = appendNew(out, []string{glob})
			case strings.ContainsAny(base, "*?"):
				// A glob of files by name holds the tests among them: those of its own folder and file
				// name, and those of a tests folder only when its folder takes every depth.
				dot := strings.LastIndex(base, ".")
				for _, kind := range []string{".test", ".spec"} {
					out = appendNew(out, []string{strings.Join(append(slices.Clone(dir), base[:dot]+kind+base[dot:]), "/")})
				}
				if len(dir) > 0 && dir[len(dir)-1] == "**" {
					out = appendNew(out, []string{strings.Join(append(slices.Clone(dir), testFolder, "**", base), "/")})
				}
			}
			continue
		}
		if n > 0 && segments[n-1] == "**" {
			segments = segments[:n-1]
		}
		if slices.Contains(segments, testFolder) {
			out = appendNew(out, []string{glob})
		}
		for _, suffix := range testSuffixes {
			out = appendNew(out, []string{strings.Join(append(slices.Clone(segments), suffix), "/")})
		}
	}
	return out
}
