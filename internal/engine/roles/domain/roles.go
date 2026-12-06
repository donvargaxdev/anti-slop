// Package domain holds the role declarations the layer and coverage checks
// read: which Go package directories are domain, adapters, slices or cmd, and
// which slice owns each. Nothing is guessed from a directory's name; a role is
// whatever the project's configuration, or an init flag, declares.
//
// Import rules: each package's role comes from its path and anti-slop.yaml, from which
// `anti-slop init` writes .anti-slop/go-arch-lint.yml, the owner-scoped arrows depguard cannot
// hold, beside .golangci.yml. Check them with
// `mise exec -- go-arch-lint check --arch-file .anti-slop/go-arch-lint.yml --project-path .`.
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
	Domain   = "domain"
	Adapters = "adapters"
	Slices   = "slices"
	Cmd      = "cmd"
)

// Names is every role name, in the order generated configuration lists them.
var Names = []string{Domain, Adapters, Slices, Cmd}

// Assignment is what a package's directory has: its role, "" for none, and
// the slice that owns it, "" for none.
type Assignment struct {
	Role  string
	Slice string
}

// Assign gives the package directory dir its role and its slice. The role is
// the first listed one with a path that names dir. A package in a slice that
// no listed role names has the role slices. The slice is the first listed one
// with a path that names dir.
func Assign(c port.Config, dir string) Assignment {
	var a Assignment
	for _, role := range c.Go.Roles {
		if anyMatch(role.Paths, dir) {
			a.Role = role.Name
			break
		}
	}
	for _, slice := range c.Go.Slices {
		if anyMatch(slice.Paths, dir) {
			a.Slice = slice.Name
			break
		}
	}
	if a.Role == "" && a.Slice != "" {
		a.Role = Slices
	}
	return a
}

func anyMatch(globs []string, dir string) bool {
	return slices.ContainsFunc(globs, func(glob string) bool { return Match(glob, dir) })
}

// Validate is every problem of c, each named by the path of its key from the
// top, or none.
func Validate(c port.Config) []string {
	var problems []string
	if c.Version != port.Version {
		problems = append(problems, fmt.Sprintf("version: %d is not a version this tool reads; it reads %d", c.Version, port.Version))
	}
	seen := map[string]bool{}
	for i, role := range c.Go.Roles {
		key := fmt.Sprintf("go.roles[%d]", i)
		switch {
		case !slices.Contains(Names, role.Name):
			problems = append(problems, fmt.Sprintf("%s.name: %q is not one of %s", key, role.Name, strings.Join(Names, ", ")))
		case seen[role.Name]:
			problems = append(problems, fmt.Sprintf("%s.name: %q is listed twice", key, role.Name))
		}
		seen[role.Name] = true
		problems = append(problems, checkPaths(key, role.Paths)...)
	}
	seen = map[string]bool{}
	for i, slice := range c.Go.Slices {
		key := fmt.Sprintf("go.slices[%d]", i)
		switch {
		case !validName(slice.Name):
			problems = append(problems, fmt.Sprintf("%s.name: %q is not a name of letters, digits, - and _", key, slice.Name))
		case seen[slice.Name]:
			problems = append(problems, fmt.Sprintf("%s.name: %q is listed twice", key, slice.Name))
		}
		seen[slice.Name] = true
		problems = append(problems, checkPaths(key, slice.Paths)...)
	}
	return append(problems, checkDocCaps(c.DocCaps)...)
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
// "slices:name=glob,glob" for a slice and the globs it owns. A role or slice
// given twice has its globs joined. The result lists roles in the order of
// Names and slices in the order they first appear. Every problem is returned
// at once.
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
		name, owner, sliced := strings.Cut(key, ":")
		globs, bad := splitGlobs(list)
		for _, why := range bad {
			problems = append(problems, fmt.Sprintf("--roles %q: %s", value, why))
		}
		switch {
		case !slices.Contains(Names, name):
			problems = append(problems, fmt.Sprintf("--roles %q: %q is not one of %s", value, name, strings.Join(Names, ", ")))
		case sliced && name != Slices:
			problems = append(problems, fmt.Sprintf("--roles %q: only slices takes a slice name, as slices:name", value))
		case sliced && !validName(owner):
			problems = append(problems, fmt.Sprintf("--roles %q: %q is not a name of letters, digits, - and _", value, owner))
		case sliced:
			declared.Slices = addSlice(declared.Slices, owner, globs)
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

func addSlice(list []port.Slice, name string, globs []string) []port.Slice {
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
// declared role or slice replaces the globs of the one base has under its
// name; one base lacks is added after the others; what declared does not name
// stays as base has it. A zero base gives a new configuration.
func Merge(base port.Config, module string, declared port.Go) port.Config {
	merged := port.Config{Version: port.Version, Go: port.Go{Module: base.Go.Module}}
	if module != "" {
		merged.Go.Module = module
	}
	merged.Go.Roles = slices.Clone(base.Go.Roles)
	for _, role := range declared.Roles {
		at := slices.IndexFunc(merged.Go.Roles, func(r port.Role) bool { return r.Name == role.Name })
		if at < 0 {
			merged.Go.Roles = append(merged.Go.Roles, role)
		} else {
			merged.Go.Roles[at].Paths = role.Paths
		}
	}
	merged.Go.Slices = slices.Clone(base.Go.Slices)
	for _, slice := range declared.Slices {
		at := slices.IndexFunc(merged.Go.Slices, func(s port.Slice) bool { return s.Name == slice.Name })
		if at < 0 {
			merged.Go.Slices = append(merged.Go.Slices, slice)
		} else {
			merged.Go.Slices[at].Paths = slice.Paths
		}
	}
	merged.DocCaps = maps.Clone(base.DocCaps)
	if merged.DocCaps == nil {
		merged.DocCaps = DefaultDocCaps()
	}
	return merged
}

// Equal is whether a and b say the same.
func Equal(a, b port.Config) bool {
	return a.Version == b.Version && a.Go.Module == b.Go.Module &&
		(a.DocCaps == nil) == (b.DocCaps == nil) && maps.Equal(a.DocCaps, b.DocCaps) &&
		slices.EqualFunc(a.Go.Roles, b.Go.Roles, func(x, y port.Role) bool {
			return x.Name == y.Name && slices.Equal(x.Paths, y.Paths)
		}) &&
		slices.EqualFunc(a.Go.Slices, b.Go.Slices, func(x, y port.Slice) bool {
			return x.Name == y.Name && slices.Equal(x.Paths, y.Paths)
		})
}

// Declared is whether any role or slice is declared. Until one is, the
// role-based rules only report.
func Declared(c port.Config) bool {
	return len(c.Go.Roles) > 0 || len(c.Go.Slices) > 0
}
