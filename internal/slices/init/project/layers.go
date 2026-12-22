package project

import (
	"encoding/json"
	"strings"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/rules/suppressions"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// layerRunner is the Reviewdog runner of the import policy. Until a role is
// declared there is no policy file and the runner only says so.
const layerRunner = `  go-arch-lint:
    cmd: >-
      if test -f ` + port.LayerFile + `;
      then go-arch-lint check --arch-file ` + port.LayerFile + ` --project-path . --output-color=false;
      else echo "No roles are declared in anti-slop.yaml, so role-based rules only report." >&2;
      fi
    errorformat: ["Component %m in %f:%l"]
`

// renderLayers is the go-arch-lint configuration of layers: a component for
// each role and owner, the components each may import and the third-party
// packages core may use. Every other component may import any third-party
// package. init's own folder and the licence sources the notices task copies are
// not a part of the project; only a Go project gets either the policy or the task.
func renderLayers(layers rolesport.Layers) []byte {
	var b strings.Builder
	b.WriteString(port.LayerHeader)
	b.WriteString("version: 3\nworkdir: .\n")
	b.WriteString("exclude:\n  - " + quote(".anti-slop") + "\n  - " + quote(noticesDirectory) + "\n")
	if len(layers.Vendors) > 0 {
		b.WriteString("vendors:\n")
		for _, v := range layers.Vendors {
			b.WriteString("  " + quote(v.Name) + ":\n    in:\n")
			writeList(&b, "      ", v.Paths)
		}
	}
	b.WriteString("components:\n")
	for _, c := range layers.Components {
		b.WriteString("  " + quote(c.Name) + ":\n    in:\n")
		writeList(&b, "      ", c.Dirs)
	}
	b.WriteString("deps:\n")
	for _, c := range layers.Components {
		b.WriteString("  " + quote(c.Name) + ":\n")
		if c.AnyVendor {
			b.WriteString("    anyVendorDeps: true\n")
		} else if len(c.CanUse) > 0 {
			b.WriteString("    canUse:\n")
			writeList(&b, "      ", c.CanUse)
		}
		if c.Any {
			b.WriteString("    anyProjectDeps: true\n")
			continue
		}
		b.WriteString("    mayDependOn:\n")
		writeList(&b, "      ", c.MayImport)
	}
	return []byte(b.String())
}

func writeList(b *strings.Builder, indent string, items []string) {
	for _, item := range items {
		b.WriteString(indent + "- " + quote(item) + "\n")
	}
}

// quote is s as a YAML double-quoted string, which reads the escapes of JSON.
func quote(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}

func init() {
	register(check{name: "import-rules", doc: "import-rules.md", plan: func(stacks port.Stacks) *contribution {
		if stacks.Layers == nil || stacks.Layers.BoundariesOnly {
			return nil
		}
		files := map[string][]byte{".anti-slop/go/suppressions/suppressions.go": source(suppressions.Source)}
		if len(stacks.Layers.Components) > 0 {
			files[port.LayerFile] = renderLayers(*stacks.Layers)
		}
		return &contribution{files: files, tools: []tool{goArchLint}, runner: layerRunner, runnerAfterGo: true}
	}})
}
