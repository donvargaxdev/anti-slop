package config

import (
	"bytes"
	"errors"

	"go.yaml.in/yaml/v3"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

const header = `# Roles of the Go packages, read by the layer and coverage checks.
# The roles are core, features, adapters and entry. A role lists globs of package
# directories, written from this file's folder with "/": * and ? match inside one
# directory name and a whole ** segment matches any number of directories. A package
# has the first listed role that names it, and the first feature that names it owns
# it. Nothing is guessed from a directory's name: role-based rules only report
# until a role or a feature is declared here.
#
# The typescript key declares the same for TypeScript files: its globs name files, such as
# packages/core/** or apps/api/src/server.ts, and its two lists name npm packages.
#
# core_imports lists the third-party packages core's code may import, and
# core_test_imports the ones its tests may import too: core imports nothing else
# outside the standard library.
#
# doc_caps maps the path of a document to the most characters it may hold, which
# is its size in bytes for ASCII text. The lint task reports a document over its
# cap and skips one that is absent. Edit the sizes and add or remove paths here.
`

type document struct {
	Version    int             `yaml:"version"`
	Go         *goPart         `yaml:"go,omitempty"`
	TypeScript *tsPart         `yaml:"typescript,omitempty"`
	DocCaps    *map[string]int `yaml:"doc_caps,omitempty"`
}

type tsPart struct {
	Roles           []named  `yaml:"roles"`
	Features        []named  `yaml:"features"`
	CoreImports     []string `yaml:"core_imports"`
	CoreTestImports []string `yaml:"core_test_imports"`
}

type goPart struct {
	Module          string   `yaml:"module,omitempty"`
	Roles           []named  `yaml:"roles"`
	Features        []named  `yaml:"features"`
	CoreImports     []string `yaml:"core_imports"`
	CoreTestImports []string `yaml:"core_test_imports"`
}

type named struct {
	Name  string   `yaml:"name"`
	Paths []string `yaml:"paths"`
}

// render writes c in the format's key order, one key per line. The go key is left out
// when the project has no Go to say anything about.
func render(c port.Config) ([]byte, error) {
	doc := document{Version: c.Version}
	declaresGo := c.Go.Module != "" || len(c.Go.Roles) > 0 || len(c.Go.Slices) > 0 ||
		len(c.Go.CoreImports) > 0 || len(c.Go.CoreTestImports) > 0
	if declaresGo || c.DocCaps == nil {
		doc.Go = &goPart{
			Module: c.Go.Module, Roles: []named{}, Features: []named{},
			CoreImports: append([]string{}, c.Go.CoreImports...), CoreTestImports: append([]string{}, c.Go.CoreTestImports...),
		}
	}
	for _, role := range c.Go.Roles {
		doc.Go.Roles = append(doc.Go.Roles, named{role.Name, role.Paths})
	}
	for _, feature := range c.Go.Slices {
		doc.Go.Features = append(doc.Go.Features, named{feature.Name, feature.Paths})
	}
	if t := c.TypeScript; len(t.Roles) > 0 || len(t.Slices) > 0 || len(t.CoreImports) > 0 || len(t.CoreTestImports) > 0 {
		doc.TypeScript = &tsPart{
			Roles: []named{}, Features: []named{},
			CoreImports: append([]string{}, t.CoreImports...), CoreTestImports: append([]string{}, t.CoreTestImports...),
		}
		for _, role := range t.Roles {
			doc.TypeScript.Roles = append(doc.TypeScript.Roles, named{role.Name, role.Paths})
		}
		for _, feature := range t.Slices {
			doc.TypeScript.Features = append(doc.TypeScript.Features, named{feature.Name, feature.Paths})
		}
	}
	if c.DocCaps != nil {
		doc.DocCaps = &c.DocCaps
	}
	var out bytes.Buffer
	out.WriteString(header)
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	err := errors.Join(encoder.Encode(doc), encoder.Close())
	return out.Bytes(), err
}
