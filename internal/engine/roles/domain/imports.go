package domain

import (
	"fmt"
	"slices"
	"strings"
)

// checkImports is every problem of the import paths listed under key. An entry
// is a package path or a module path, as an import statement writes it, so it
// holds no glob, space or quote and is not written twice.
func checkImports(key string, paths []string) []string {
	var problems []string
	for i, path := range paths {
		at := fmt.Sprintf("%s[%d]", key, i)
		switch {
		case !validImportPath(path):
			problems = append(problems, fmt.Sprintf("%s: %q is not an import path", at, path))
		case slices.Contains(paths[:i], path):
			problems = append(problems, fmt.Sprintf("%s: %q is listed twice", at, path))
		}
	}
	return problems
}

// validImportPath is whether path is slash-separated segments of the characters
// a Go import path holds, with no empty segment and no "." or ".." one.
func validImportPath(path string) bool {
	if path == "" {
		return false
	}
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
		for _, r := range segment {
			letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
			if !letter && !strings.ContainsRune("-._~+", r) {
				return false
			}
		}
	}
	return true
}
