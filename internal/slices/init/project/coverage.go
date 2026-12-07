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
var itosCC = tool{"github:donvargax/itos-cc", "0.61.1", "donvargax/itos-cc", []release{
	{"linux-x64", "itos-cc-0.61.1-linux-amd64.tar.gz", "239abbff1bb3cfd1ac7ff3027159781900ffc8d70752c9e8cbcbf3462540e7a6"},
	{"linux-arm64", "itos-cc-0.61.1-linux-arm64.tar.gz", "1b2b43b17731ab7f079f9ed86fcceabeafde960a93dc00c81b29c49156c87c8d"},
	{"macos-x64", "itos-cc-0.61.1-darwin-amd64.tar.gz", "3925857489f6be40b76f34bc6f5387fe6f5f19bd159c0b2f258617946cbe3e59"},
	{"macos-arm64", "itos-cc-0.61.1-darwin-arm64.tar.gz", "511e06a2dbc1eff7b4f14e006c24befe8ef6a3de4c5c416ca68989a23faa883a"},
	{"windows-x64", "itos-cc-0.61.1-windows-amd64.zip", "120b7b673a7a9d4a9a1039ef71a74aa68b9882af6b0511500798d642e5b7697e"},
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
