package config

import (
	"bytes"

	"go.yaml.in/yaml/v3"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

const header = `# Roles of the Go packages, read by the layer and coverage checks.
# A role lists globs of package directories, written from this file's folder with
# "/": * and ? match inside one directory name and a whole ** segment matches any
# number of directories. A package has the first listed role that names it, and
# the first slice that names it owns it. Nothing is guessed from a directory's
# name: role-based rules only report until a role or a slice is declared here.
`

type document struct {
	Version int    `yaml:"version"`
	Go      goPart `yaml:"go"`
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

// render writes c in the format's key order, one key per line.
func render(c port.Config) ([]byte, error) {
	doc := document{Version: c.Version, Go: goPart{Module: c.Go.Module, Roles: []named{}, Slices: []named{}}}
	for _, role := range c.Go.Roles {
		doc.Go.Roles = append(doc.Go.Roles, named{role.Name, role.Paths})
	}
	for _, slice := range c.Go.Slices {
		doc.Go.Slices = append(doc.Go.Slices, named{slice.Name, slice.Paths})
	}
	var out bytes.Buffer
	out.WriteString(header)
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(doc); err != nil {
		return nil, err
	}
	return out.Bytes(), encoder.Close()
}
