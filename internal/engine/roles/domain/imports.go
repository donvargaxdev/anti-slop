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

// checkPackages is every problem of the npm package names listed under key. An entry is a
// package name, as an import statement writes it before any subpath, so it is not a path and
// holds no character a pattern reads, and is not written twice.
func checkPackages(key string, names []string) []string {
	var problems []string
	for i, name := range names {
		at := fmt.Sprintf("%s[%d]", key, i)
		switch {
		case !ValidPackageName(name):
			problems = append(problems, fmt.Sprintf("%s: %q is not an npm package name", at, name))
		case slices.Contains(names[:i], name):
			problems = append(problems, fmt.Sprintf("%s: %q is listed twice", at, name))
		}
	}
	return problems
}

// ValidPackageName is whether name is an npm package name, "name" or "@scope/name", in the
// characters npm has allowed for a new package: lowercase letters, digits and - . _ ~ . None
// is a character a gitignore pattern or a path reads.
func ValidPackageName(name string) bool {
	if len(name) > 214 {
		return false
	}
	scope, base, scoped := strings.Cut(name, "/")
	if !scoped {
		scope, base = "", name
	} else if !strings.HasPrefix(scope, "@") || strings.Contains(base, "/") {
		return false
	} else if !validNameSegment(scope[1:]) {
		return false
	}
	return validNameSegment(base)
}

func validNameSegment(segment string) bool {
	if segment == "" || segment[0] == '.' || segment[0] == '_' {
		return false
	}
	for _, r := range segment {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~", r)) {
			return false
		}
	}
	return true
}
