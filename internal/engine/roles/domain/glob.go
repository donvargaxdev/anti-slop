package domain

import (
	"fmt"
	"strings"
)

// CheckGlob is why pattern is not a role glob, or "" when it is. A glob is a
// relative package directory with "/" as the separator. A segment may hold the
// wildcards "*" and "?", and a segment that is exactly "**" matches any number
// of directories, none included. "." names the project's root directory.
func CheckGlob(pattern string) string {
	if pattern == "" {
		return "is empty"
	}
	if pattern == "." {
		return ""
	}
	if strings.ContainsAny(pattern, "\\[]{}") {
		return fmt.Sprintf("%q uses a character no glob supports: \\ [ ] { }", pattern)
	}
	for segment := range strings.SplitSeq(pattern, "/") {
		switch {
		case segment == "":
			return fmt.Sprintf("%q has an empty path segment", pattern)
		case segment == "." || segment == "..":
			return fmt.Sprintf("%q has a %q segment, and globs are written from the project root", pattern, segment)
		case segment != "**" && strings.Contains(segment, "**"):
			return fmt.Sprintf("%q mixes ** with other characters in one segment", pattern)
		}
	}
	return ""
}

// Match is whether the glob names the package directory dir, a path from the
// project root written with "/" ("." for the root itself). Both must be
// valid; an invalid glob matches nothing.
func Match(glob, dir string) bool {
	if CheckGlob(glob) != "" {
		return false
	}
	return matchSegments(segments(glob), segments(dir))
}

func segments(path string) []string {
	if path == "." {
		return nil
	}
	return strings.Split(path, "/")
}

func matchSegments(pattern, path []string) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			for skip := 0; skip <= len(path); skip++ {
				if matchSegments(pattern[1:], path[skip:]) {
					return true
				}
			}
			return false
		}
		if len(path) == 0 || !matchSegment(pattern[0], path[0]) {
			return false
		}
		pattern, path = pattern[1:], path[1:]
	}
	return len(path) == 0
}

func matchSegment(pattern, name string) bool {
	return matchRunes([]rune(pattern), []rune(name))
}

func matchRunes(pattern, name []rune) bool {
	for len(pattern) > 0 {
		switch pattern[0] {
		case '*':
			for skip := 0; skip <= len(name); skip++ {
				if matchRunes(pattern[1:], name[skip:]) {
					return true
				}
			}
			return false
		case '?':
			if len(name) == 0 {
				return false
			}
		default:
			if len(name) == 0 || name[0] != pattern[0] {
				return false
			}
		}
		pattern, name = pattern[1:], name[1:]
	}
	return len(name) == 0
}
