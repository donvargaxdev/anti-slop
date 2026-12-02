package domain

import (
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
const (
	rootFile  = `[^/]+\.go`
	rootFiles = "^" + rootFile + "$"
)

// GlobPattern is the regular expression that matches the whole of every package
// directory the glob names, and nothing else. The glob must be valid, as every
// glob of a configuration that passed Validate is. The root directory "." is
// the files of the root, as the coverage tool names them.
//
// The coverage tool matches an override against the path of each file as well as
// each package, so a pattern that matched a file would hold the file to the
// floor alone. A pattern therefore never matches a name that ends in ".go", the
// files, except the files of the root, which are packages of their own and which
// only "." and "**" name. A directory whose name ends in ".go" is the one
// package such a wildcard cannot name.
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
			b.WriteString("(" + rootFile + "|([^/]+/)*" + notGoSuffix("*") + ")")
		case part == "**" && last:
			s := strings.TrimSuffix(b.String(), "/")
			b.Reset()
			b.WriteString(s + "(/([^/]+/)*" + notGoSuffix("*") + ")?")
		case part == "**":
			b.WriteString("([^/]+/)*")
		case last:
			b.WriteString(notGoSuffix(part))
		case i == len(parts)-2 && parts[i+1] == "**":
			b.WriteString(notGoSuffix(part) + "/")
		default:
			b.WriteString(segmentPattern(part) + "/")
		}
	}
	b.WriteString("$")
	return b.String()
}

// quoteMeta escapes the characters of a regular expression that mean something
// but themselves. The domain imports no regexp package, so it does it itself.
func quoteMeta(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\.+*?()|[]{}^$`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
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
			b.WriteString(quoteMeta(string(r)))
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

// class is a set of characters of a segment, which never holds "/": its
// pattern, and whether it holds a character.
type class struct {
	pattern string
	has     func(rune) bool
}

func except(c rune) class {
	return class{"[^/" + string(c) + "]", func(r rune) bool { return r != c }}
}

func only(c rune) class {
	return class{quoteMeta(string(c)), func(r rune) bool { return r == c }}
}

// notGoSuffix is the pattern of the names the segment glob matches that do not
// end in ".go": those that end in something but "o", in "o" but not "go", and in
// "go" but not ".go", and the two names too short to have a character before.
// A segment that can only end in ".go" keeps its own pattern.
func notGoSuffix(segment string) string {
	tokens := []rune(segment)
	var names []string
	for _, ending := range [][]class{
		{except('o')},
		{except('g'), only('o')},
		{except('.'), only('g'), only('o')},
	} {
		if name, ok := endingIn(tokens, ending); ok {
			names = append(names, name)
		}
	}
	for _, short := range []string{"o", "go"} {
		if matchSegment(segment, short) {
			names = append(names, short)
		}
	}
	if len(names) == 0 {
		return segmentPattern(segment)
	}
	return oneOf(names)
}

func oneOf(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return "(" + strings.Join(names, "|") + ")"
}

// endingIn is the pattern of the names the glob tokens match whose last
// characters are in the classes, in order, and false when there are none.
func endingIn(tokens []rune, ending []class) (string, bool) {
	if len(ending) == 0 {
		return segmentPattern(string(tokens)), true
	}
	if len(tokens) == 0 {
		return "", false
	}
	rest, token := tokens[:len(tokens)-1], tokens[len(tokens)-1]
	n := len(ending)
	switch token {
	case '*':
		// The star gives exactly the last j characters, or all of them and more.
		var names []string
		for j := range n {
			if head, ok := endingIn(rest, ending[:n-j]); ok {
				names = append(names, head+classes(ending[n-j:]))
			}
		}
		return oneOf(append(names, segmentPattern(string(rest))+"[^/]*"+classes(ending))), true
	case '?':
		head, ok := endingIn(rest, ending[:n-1])
		return head + ending[n-1].pattern, ok
	default:
		head, ok := endingIn(rest, ending[:n-1])
		return head + quoteMeta(string(token)), ok && ending[n-1].has(token)
	}
}

func classes(list []class) string {
	var b strings.Builder
	for _, c := range list {
		b.WriteString(c.pattern)
	}
	return b.String()
}
