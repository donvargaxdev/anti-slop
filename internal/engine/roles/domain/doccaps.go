package domain

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// DocCapMax is the largest cap a project may set: a document is read whole by an agent, so
// a cap past it holds nothing.
const DocCapMax = 1 << 30

// DefaultDocCaps are the caps init writes for a project that has none: the documents an
// agent reads whole at every start, at the sizes that keep them short.
func DefaultDocCaps() map[string]int {
	return map[string]int{
		"AGENTS.md": 8192,
		"MAP.md":    2048,
		"docs/architecture/01-introduction-and-goals.md":   2048,
		"docs/architecture/02-architecture-constraints.md": 2048,
		"docs/architecture/09-architecture-decisions.md":   2048,
	}
}

// checkDocCaps is every problem of the caps, each named by the path of its key. Init puts
// each path in a Vale configuration section, so only a plain path of the project passes.
func checkDocCaps(caps map[string]int) []string {
	var problems []string
	for _, path := range slices.Sorted(maps.Keys(caps)) {
		key := "doc_caps." + path
		if why := checkDocPath(path); why != "" {
			problems = append(problems, key+": "+why)
		}
		if size := caps[path]; size < 1 || size > DocCapMax {
			problems = append(problems, fmt.Sprintf("%s: %d is not a size from 1 to %d", key, size, DocCapMax))
		}
	}
	return problems
}

// checkDocPath is why path is not a file of the project, written from its root with "/", ""
// when it is. It is a literal file, so a glob character is refused, and only the characters
// of an ordinary file name are let through, as the path is written into a Vale section name.
func checkDocPath(path string) string {
	if path == "" {
		return "is empty"
	}
	for _, r := range path {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !letter && !strings.ContainsRune("-_./", r) {
			return fmt.Sprintf("names a path with %q, which is not a letter, a digit or one of - _ . /", r)
		}
	}
	for _, segment := range strings.Split(path, "/") {
		switch segment {
		case "":
			return "is not a file written from the project's root with /: it has an empty segment"
		case ".", "..":
			return "is not a file written from the project's root with /: it has a " + segment + " segment"
		}
	}
	return ""
}

// DocCap is the cap of one document.
type DocCap struct {
	Path string
	Max  int
}

// SortedDocCaps are the caps of c by path.
func SortedDocCaps(c port.Config) []DocCap {
	var out []DocCap
	for _, path := range slices.Sorted(maps.Keys(c.DocCaps)) {
		out = append(out, DocCap{path, c.DocCaps[path]})
	}
	return out
}
