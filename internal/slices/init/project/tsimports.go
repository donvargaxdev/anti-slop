package project

import (
	"bytes"
	"encoding/json"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// oxlintFile is the Oxlint configuration init writes for TypeScript.
const oxlintFile = "oxlintrc.json"

// oxlintHeader is the first line of an oxlintrc.json that holds import boundaries. Oxlint reads
// comments in its configuration. Deleting the line makes the file the project's.
const oxlintHeader = "// Written by anti-slop init from the typescript roles in anti-slop.yaml. Edit them there.\n"

// oxlintrc is the Oxlint configuration for the stacks: the template, which extends the
// landmines plugin, while the roles give no boundary, and with the boundaries in overrides once
// they do.
func oxlintrc(stacks port.Stacks) []byte {
	if stacks.Layers == nil || len(stacks.Layers.Boundaries) == 0 {
		return oxlintConfig
	}
	var overrides []boundaryOverride
	for _, boundary := range stacks.Layers.Boundaries {
		overrides = append(overrides, boundaryOverride{Files: boundary.Files, Rules: map[string]any{"no-restricted-imports": restrictions(boundary.Restrictions)}})
	}
	var out bytes.Buffer
	out.WriteString(oxlintHeader)
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(boundaryDocument{
		Extends:        []string{".anti-slop/landmines/configs/recommended.json"},
		IgnorePatterns: []string{".anti-slop/**"},
		Overrides:      overrides,
	})
	return out.Bytes()
}

type boundaryDocument struct {
	Extends        []string           `json:"extends"`
	IgnorePatterns []string           `json:"ignorePatterns"`
	Overrides      []boundaryOverride `json:"overrides"`
}

type boundaryOverride struct {
	Files []string       `json:"files"`
	Rules map[string]any `json:"rules"`
}

type restrictedPath struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

type restrictedPattern struct {
	Group   []string `json:"group"`
	Message string   `json:"message"`
}

// restrictions is the options of no-restricted-imports for the restrictions: each exact module
// name is a path and each group of patterns one pattern entry, under the message of its reason.
func restrictions(list []rolesport.Restriction) []any {
	paths := []restrictedPath{}
	patterns := []restrictedPattern{}
	named := map[string]bool{}
	for _, r := range list {
		for _, name := range r.Names {
			if !named[name] {
				paths = append(paths, restrictedPath{name, r.Message})
			}
			named[name] = true
		}
		if len(r.Patterns) > 0 {
			patterns = append(patterns, restrictedPattern{r.Patterns, r.Message})
		}
	}
	return []any{"error", map[string]any{"paths": paths, "patterns": patterns}}
}

// replacesOxlint is whether existing, the contents of the file called name, is the
// oxlintrc.json an earlier init wrote before it held any header, which a later init may replace
// as it replaces a file with one.
func replacesOxlint(name string, existing []byte) bool {
	return name == oxlintFile && bytes.Equal(existing, oxlintConfig)
}
