package project

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// valeStylesFolder is the folder of Vale's styles init writes, which holds one style for each
// distinct cap and, linked in by the lint runners, the pinned ai-tells.
const valeStylesFolder = ".anti-slop/vale"

// capsReviewdogFile is the Reviewdog configuration of the cap check. A cap finding is about the
// whole file and Vale puts it on the first line, so the lint task runs this configuration
// with no diff filter: the finding shows even when the change touched another line.
const capsReviewdogFile = ".anti-slop/reviewdog-caps.yml"

var capsRunner = "runner:\n  doc-caps:\n    cmd: >-\n      " + valeStyles +
	`vale --config=.vale.ini --no-global --no-exit --output=line --filter='.Name matches "^Cap[0-9]"' .` + "\n" +
	"    errorformat: [\"%f:%l:%c:%m\"]\n"

// proseSuffixes are the file names the prose section of .vale.ini names.
var proseSuffixes = []string{".md", ".markdown", ".mdx", ".rst", ".adoc", ".asciidoc", ".txt"}

func init() {
	register(check{name: "doc-caps", doc: "doc-caps.md", plan: func(stacks port.Stacks) *contribution {
		if !stacks.Prose || stacks.DocCaps == nil {
			return nil
		}
		c := &contribution{files: map[string][]byte{capsReviewdogFile: []byte(configHeader + capsRunner)}}
		var sections strings.Builder
		for _, limit := range stacks.DocCaps.List {
			style := "Cap" + strconv.Itoa(limit.Max)
			c.files[path.Join(valeStylesFolder, style, "Size.yml")] = capRule(limit.Max)
			styles := style
			if slices.ContainsFunc(proseSuffixes, func(suffix string) bool {
				return strings.HasSuffix(strings.ToLower(limit.Path), suffix)
			}) {
				// A section replaces the styles of the prose one, so a prose file keeps them.
				styles = "ai-tells, " + style
			}
			fmt.Fprintf(&sections, "\n[%s]\nBasedOnStyles = %s\n", limit.Path, styles)
		}
		c.valeSections = sections.String()
		return c
	}})
}

// capsHeader is the first line of a Vale rule that init wrote for a cap.
const capsHeader = "# Written by anti-slop init from the doc_caps in anti-slop.yaml. Edit them there.\n"

// capRule is the Vale rule that fails a file of more than most characters: an occurrence of
// any character, with the whole file as its scope. The count is the characters of the file,
// which are its bytes for ASCII text. Vale never checks a file that is not there.
func capRule(most int) []byte {
	return fmt.Appendf(nil, capsHeader+`extends: occurrence
message: "is %%d characters, over its cap of %d: shorten it"
level: error
scope: raw
max: %d
token: '(?s).'
`, most, most)
}
