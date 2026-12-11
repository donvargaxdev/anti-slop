package project

import (
	_ "embed"
	"strconv"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// coverageTask is the one-line mise task of itos-cc's per-package floors.
//
//go:embed templates/coverage.toml
var coverageTask string

// floorsFile is itos-cc's own configuration, where the floors of coverage.floors live.
const floorsFile = "itos-cc.yaml"

// declaredFloor is the percentage each package of a declared role or slice is held to.
const declaredFloor = 80

// itosCC is the pinned tool that measures coverage, merges the unit and scenario results
// and compares each package with its floor. The checksums are the release's own, which
// its checksums.txt and the release assets' digests give alike.
var itosCC = tool{"github:donvargax/itos-cc", "0.62.0", "donvargax/itos-cc", []release{
	{"linux-x64", "itos-cc-0.62.0-linux-amd64.tar.gz", "1975221d2e6f682cadca49e4e1d0d5f06de859f57da7a2099057272445bdbbfe"},
	{"linux-arm64", "itos-cc-0.62.0-linux-arm64.tar.gz", "e4727d25aa12c8ce806a90be60589e1537654000e7b9dcc010329c7f70b01947"},
	{"macos-x64", "itos-cc-0.62.0-darwin-amd64.tar.gz", "436b3f05ba528cefcb050808061f0009eda4e3e79e97df5f197c18e85988ddfd"},
	{"macos-arm64", "itos-cc-0.62.0-darwin-arm64.tar.gz", "3debbdd3d9a1bebb4acbbc51b7580982c0c298dbfe840b7c1a7a616bdb9be601"},
	{"windows-x64", "itos-cc-0.62.0-windows-amd64.zip", "29becb3f87741465443f67105097e928788bb27222478e9e627597a3f6812556"},
}, nil}

func init() {
	register(check{name: "coverage", doc: "coverage.md", plan: func(stacks port.Stacks) *contribution {
		if !stacks.Coverage {
			return nil
		}
		return &contribution{tools: []tool{itosCC}, tasks: coverageTask, files: floorsFiles(stacks)}
	}})
}

// floorsFiles is the itos-cc.yaml of the declared globs, whose one coverage.floors entry
// carries the marker of init's own. A project that declares none gets no file. The text is
// written out, not encoded, so a document of known shape has no error path. A glob is a
// double-quoted scalar, and Go's quoting of it is YAML's.
func floorsFiles(stacks port.Stacks) map[string][]byte {
	if stacks.Layers == nil || len(stacks.Layers.Globs) == 0 {
		return nil
	}
	var out strings.Builder
	out.WriteString("coverage:\n  floors:\n    " + ownedMarker + "\n    - paths:\n")
	for _, glob := range stacks.Layers.Globs {
		out.WriteString("        - " + strconv.Quote(glob) + "\n")
	}
	out.WriteString("      floor: " + strconv.Itoa(declaredFloor) + "\n")
	return map[string][]byte{floorsFile: []byte(out.String())}
}
