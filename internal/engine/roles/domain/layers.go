package domain

import (
	"fmt"
	"slices"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// Unassigned names the component of the packages that no role and no feature
// names. The policy does not judge them: they may import any package, and every
// package but core may import them.
const Unassigned = "unassigned"

// patternCharacters are the characters a directory name may not hold for a tool
// to read it as itself. No import path holds one, so such a directory is not
// a package the policy can name and is left out of it.
const patternCharacters = "*?[]{}"

// Layering is the import policy of the declared roles over the package
// directories dirs. A package's component is its role and, for features and
// adapters, the feature that owns it. The rules are:
//
//   - core imports core, the standard library and the third-party packages the
//     configuration names, and nothing else;
//   - a feature's packages import core, their own feature's packages and the
//     features no feature owns, never an adapter and never another feature;
//   - an adapter imports core and the feature that owns it, and an adapter of
//     another feature or of none is another component;
//   - entry imports every package, as it wires the adapters.
//
// The policy reads only what the configuration declares: a directory that no
// role and no feature names is Unassigned, whatever it is called. Nothing is
// returned until a role or a feature names a package.
func Layering(c port.Config, dirs []string) port.Layers {
	if !Declared(c) {
		return port.Layers{}
	}
	groups := map[string][]string{}
	for _, dir := range dirs {
		if strings.ContainsAny(dir, patternCharacters) {
			continue
		}
		name := componentName(Assign(c, dir))
		groups[name] = append(groups[name], dir)
	}
	if len(groups) == 0 || len(groups) == 1 && groups[Unassigned] != nil {
		return port.Layers{}
	}
	var layers port.Layers
	for _, name := range componentOrder(c) {
		dirs, ok := groups[name]
		if !ok {
			continue
		}
		next := component(name, dirs)
		switch {
		case name == Entry, name == Unassigned:
			next.Any, next.AnyVendor = true, true
		case name == Core:
			next.MayImport = present(groups, Core)
			next.CanUse, layers.Vendors = coreVendors(c)
		default:
			next.MayImport = present(groups, mayImport(name)...)
			next.AnyVendor = true
		}
		layers.Components = append(layers.Components, next)
	}
	return layers
}

// componentName is the component of a package with the assignment a.
func componentName(a Assignment) string {
	switch {
	case a.Role == Core, a.Role == Entry:
		return a.Role
	case a.Role == Features && a.Slice != "":
		return featurePrefix + a.Slice
	case a.Role == Adapters && a.Slice != "":
		return adaptersPrefix + a.Slice
	case a.Role == Features, a.Role == Adapters:
		return a.Role
	}
	return Unassigned
}

const (
	featurePrefix  = "feature-"
	adaptersPrefix = "adapters-"
)

// componentOrder is every name a component may have, in the order the policy
// lists them: each feature's packages, each feature's adapters, then the
// unowned roles, the unassigned packages and entry last.
func componentOrder(c port.Config) []string {
	var names []string
	for _, feature := range c.Go.Slices {
		names = append(names, featurePrefix+feature.Name)
	}
	for _, feature := range c.Go.Slices {
		names = append(names, adaptersPrefix+feature.Name)
	}
	return append(names, Core, Features, Adapters, Unassigned, Entry)
}

// mayImport is the components a component other than core and entry may
// import, itself first. Those that hold no package are left out by present.
func mayImport(name string) []string {
	switch {
	case strings.HasPrefix(name, featurePrefix):
		return []string{name, Features, Core, Unassigned}
	case strings.HasPrefix(name, adaptersPrefix):
		owner := featurePrefix + strings.TrimPrefix(name, adaptersPrefix)
		return []string{name, owner, Core, Unassigned}
	case name == Features:
		return []string{Features, Core, Unassigned}
	default:
		return []string{Adapters, Core, Unassigned}
	}
}

func present(groups map[string][]string, names ...string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return groups[name] == nil })
}

// coreVendors names the third-party packages core may import, which are the
// ones for its code and for its tests: go-arch-lint reads a package's test
// files with the package, so it holds one list for both.
func coreVendors(c port.Config) ([]string, []port.Vendor) {
	var names []string
	var vendors []port.Vendor
	listed := append(slices.Clone(c.Go.CoreImports), c.Go.CoreTestImports...)
	for _, path := range slices.Compact(slices.Sorted(slices.Values(listed))) {
		name := fmt.Sprintf("core-import-%d", len(vendors)+1)
		names = append(names, name)
		vendors = append(vendors, port.Vendor{Name: name, Paths: []string{path, path + "/**"}})
	}
	return names, vendors
}

// Globs are every glob c declares for its roles, then for its features, in the order
// declared, each once.
func Globs(c port.Config) []string {
	var globs []string
	add := func(paths []string) {
		for _, glob := range paths {
			if !slices.Contains(globs, glob) {
				globs = append(globs, glob)
			}
		}
	}
	for _, role := range c.Go.Roles {
		add(role.Paths)
	}
	for _, feature := range c.Go.Slices {
		add(feature.Paths)
	}
	return globs
}

func component(name string, dirs []string) port.Component {
	dirs = slices.Clone(dirs)
	slices.Sort(dirs)
	return port.Component{Name: name, Dirs: dirs}
}
