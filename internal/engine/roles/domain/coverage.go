package domain

import (
	"regexp"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// FloorPercent is the least statement coverage a package of a declared role
// needs. It is the floor the domain packages of this repository are held to.
const FloorPercent = 80

// Floors is the coverage floor of the declared roles: a group for each slice
// and each role, with a pattern for each of its globs. The patterns read only
// what the configuration declares, so a directory that no role and no slice
// names has no floor, whatever it is called. Nothing is grouped until a role or
// a slice is declared.
func Floors(c port.Config) port.Floors {
	floors := port.Floors{Percent: FloorPercent}
	for _, slice := range c.Go.Slices {
		floors.Groups = append(floors.Groups, group("slice-"+slice.Name, slice.Paths))
	}
	for _, role := range c.Go.Roles {
		floors.Groups = append(floors.Groups, group("role-"+role.Name, role.Paths))
	}
	return floors
}

func group(name string, globs []string) port.Group {
	g := port.Group{Name: name}
	for _, glob := range globs {
		g.Patterns = append(g.Patterns, GlobPattern(glob))
	}
	return g
}

// rootFiles names the root directory's package the way go-test-coverage does:
// it has no directory, so each of its files is a package of its own.
const rootFiles = `^[^/]+\.go$`

// GlobPattern is the regular expression that matches the whole of every package
// directory the glob names, and nothing else. The glob must be valid, as every
// glob of a configuration that passed Validate is. The root directory "." is
// the files of the root, as the coverage tool names them.
func GlobPattern(glob string) string {
	if glob == "." {
		return rootFiles
	}
	parts := collapse(strings.Split(glob, "/"))
	var b strings.Builder
	b.WriteString("^")
	for i, part := range parts {
		last := i == len(parts)-1
		switch {
		case part == "**" && last && i == 0:
			b.WriteString(".*")
		case part == "**" && last:
			s := strings.TrimSuffix(b.String(), "/")
			b.Reset()
			b.WriteString(s + "(/.+)?")
		case part == "**":
			b.WriteString("([^/]+/)*")
		default:
			b.WriteString(segmentPattern(part))
			if !last {
				b.WriteString("/")
			}
		}
	}
	b.WriteString("$")
	return b.String()
}

func segmentPattern(segment string) string {
	var b strings.Builder
	for _, r := range segment {
		switch r {
		case '*':
			b.WriteString("[^/]*")
		case '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	return b.String()
}

// collapse joins a run of ** segments into one, which names the same directories.
func collapse(parts []string) []string {
	var kept []string
	for _, part := range parts {
		if part != "**" || len(kept) == 0 || kept[len(kept)-1] != "**" {
			kept = append(kept, part)
		}
	}
	return kept
}
