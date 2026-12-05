package domain

import (
	"slices"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// Unassigned names the component of the packages that no role and no slice
// names. The policy says nothing about them: they may import any package and
// any package may import them.
const Unassigned = "unassigned"

// patternCharacters are the characters a directory name may not hold for a tool
// to read it as itself. No import path holds one, so such a directory is not
// a package the policy can name and is left out of it.
const patternCharacters = "*?[]{}"

// Layering is the owner-scoped import policy of the declared roles over the
// package directories dirs. A package a slice owns may import the packages of
// its own slice and the packages no slice owns, except those of the cmd role.
// A package no slice owns may import only packages no slice owns, and a cmd
// package may import any package. So an edge from one slice's package to
// another's, or from a shared package into a slice, is the forbidden one.
//
// The policy reads only what the configuration declares: a directory that no
// role and no slice names is Unassigned, whatever it is called. Nothing is
// returned until a role or a slice names a package.
func Layering(c port.Config, dirs []string) port.Layers {
	if !Declared(c) {
		return port.Layers{}
	}
	groups := map[string][]string{}
	for _, dir := range dirs {
		if strings.ContainsAny(dir, patternCharacters) {
			continue
		}
		a := Assign(c, dir)
		name := Unassigned
		switch {
		case a.Slice != "":
			name = "slice-" + a.Slice
		case a.Role != "":
			name = "role-" + a.Role
		}
		groups[name] = append(groups[name], dir)
	}
	if len(groups) == 0 || len(groups) == 1 && groups[Unassigned] != nil {
		return port.Layers{}
	}
	var owners, shared []string
	for _, slice := range c.Go.Slices {
		if _, ok := groups["slice-"+slice.Name]; ok {
			owners = append(owners, "slice-"+slice.Name)
		}
	}
	for _, role := range Names {
		if _, ok := groups["role-"+role]; ok && role != Cmd {
			shared = append(shared, "role-"+role)
		}
	}
	if _, ok := groups[Unassigned]; ok {
		shared = append(shared, Unassigned)
	}
	var layers port.Layers
	for _, name := range owners {
		layers.Components = append(layers.Components, component(name, groups[name], append([]string{name}, shared...), false))
	}
	for _, name := range shared {
		layers.Components = append(layers.Components, component(name, groups[name], shared, name == Unassigned))
	}
	if dirs, ok := groups["role-"+Cmd]; ok {
		layers.Components = append(layers.Components, component("role-"+Cmd, dirs, nil, true))
	}
	return layers
}

// Globs are every glob c declares for its roles, then for its slices, in the order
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
	for _, slice := range c.Go.Slices {
		add(slice.Paths)
	}
	return globs
}

func component(name string, dirs, mayImport []string, any bool) port.Component {
	dirs = slices.Clone(dirs)
	slices.Sort(dirs)
	return port.Component{Name: name, Dirs: dirs, MayImport: mayImport, Any: any}
}
