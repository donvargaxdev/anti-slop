package config

import (
	"bytes"
	"errors"

	"go.yaml.in/yaml/v3"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

const header = `# Roles of the Go packages, read by the layer and coverage checks.
# A role lists globs of package directories, written from this file's folder with
# "/": * and ? match inside one directory name and a whole ** segment matches any
# number of directories. A package has the first listed role that names it, and
# the first slice that names it owns it. Nothing is guessed from a directory's
# name: role-based rules only report until a role or a slice is declared here.
#
# doc_caps maps the path of a document to the most characters it may hold, which
# is its size in bytes for ASCII text. The lint task reports a document over its
# cap and skips one that is absent. Edit the sizes and add or remove paths here.
`

type document struct {
	Version int             `yaml:"version"`
	Go      *goPart         `yaml:"go,omitempty"`
	DocCaps *map[string]int `yaml:"doc_caps,omitempty"`
}

type goPart struct {
	Module string  `yaml:"module,omitempty"`
	Roles  []named `yaml:"roles"`
	Slices []named `yaml:"slices"`
}

type named struct {
	Name  string   `yaml:"name"`
	Paths []string `yaml:"paths"`
}

// render writes c in the format's key order, one key per line. The go key is left out
// when the project has no Go to say anything about.
func render(c port.Config) ([]byte, error) {
	doc := document{Version: c.Version}
	declaresGo := c.Go.Module != "" || len(c.Go.Roles) > 0 || len(c.Go.Slices) > 0
	if declaresGo || c.DocCaps == nil {
		doc.Go = &goPart{Module: c.Go.Module, Roles: []named{}, Slices: []named{}}
	}
	for _, role := range c.Go.Roles {
		doc.Go.Roles = append(doc.Go.Roles, named{role.Name, role.Paths})
	}
	for _, slice := range c.Go.Slices {
		doc.Go.Slices = append(doc.Go.Slices, named{slice.Name, slice.Paths})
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
