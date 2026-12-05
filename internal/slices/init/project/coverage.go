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
var itosCC = tool{"github:donvargax/itos-cc", "0.60.0", "donvargax/itos-cc", []release{
	{"linux-x64", "itos-cc-0.60.0-linux-amd64.tar.gz", "eb0567402fa7697075e26ba8c7fadeda300a3b2921ba2196df38855830e535c5"},
	{"linux-arm64", "itos-cc-0.60.0-linux-arm64.tar.gz", "9ed617f5ca8d870a8fb81503dd39af2f085c4a5e126d8d5255c548e10e2d552b"},
	{"macos-x64", "itos-cc-0.60.0-darwin-amd64.tar.gz", "d615fe5a5376d4f25dddd2d61a5247f436eb2aa858ac17ef4ec8c4478906fed7"},
	{"macos-arm64", "itos-cc-0.60.0-darwin-arm64.tar.gz", "ca88d83363b3f76c3dbe473638be1c89ec747033f054ea981da8283141262b0e"},
	{"windows-x64", "itos-cc-0.60.0-windows-amd64.zip", "c9ca3f7d919243e79325f08fa808a77bfda25265c137be0211a77b75f45b6863"},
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
