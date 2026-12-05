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
var itosCC = tool{"github:donvargax/itos-cc", "0.60.1", "donvargax/itos-cc", []release{
	{"linux-x64", "itos-cc-0.60.1-linux-amd64.tar.gz", "e64f5a1d69d47e3295e83a375c9b011522a542baca4d91295405efed5993cc46"},
	{"linux-arm64", "itos-cc-0.60.1-linux-arm64.tar.gz", "9f27f95e5289f69b97793ce7cf7cde099f9623d8d4f83f0e38b2e95cad641d86"},
	{"macos-x64", "itos-cc-0.60.1-darwin-amd64.tar.gz", "57e52447754befc58003d4f5c248928736d3c1194b60254d30f5db8cb515a63e"},
	{"macos-arm64", "itos-cc-0.60.1-darwin-arm64.tar.gz", "9a813bc0c3e7bab9c324b44728a5040e8e537b9ceb3b699a310a938ae3f6ce53"},
	{"windows-x64", "itos-cc-0.60.1-windows-amd64.zip", "d9c3ba86728e6bc8b154e0e9beb1030c64540002640ba3a1a436b3b40d34bab4"},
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
