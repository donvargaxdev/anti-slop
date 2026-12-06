// Package suppressions reports the //nolint comments that switch off an import rule: start
// with this file and its catch and leave fixtures.
//
// It reports one that names depguard, and one that names no linter at all and so switches off
// every rule. The import rules themselves are native configuration of the upstream tools, which
// cannot report a comment that silences them.
//
// The command is internal/slices/suppressions/command, bound like conditions. Scenarios are in
// features/suppressions.feature. Run `go test ./internal/rules/suppressions/... ./cmd/anti-slop -run Suppressions`.
package suppressions

import (
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Name is the rule's name, the Category of each finding and the word that
// follows its position in a line of output.
const Name = "suppressions"

const (
	reasonBlanket = "a //nolint with no linter named suppresses every rule, the import rules included: name the linter"
	reasonImports = "//nolint:depguard suppresses the import rules: change the import or the declared roles instead"
)

// Analyzer reports each suppression of the import rules. It needs no type
// information.
var Analyzer = &analysis.Analyzer{
	Name: Name,
	Doc:  "report //nolint comments that suppress the import rules",
	Run:  run,
}

// The pattern reads a comment's text as a linter reads it, whatever its case and
// the space around its colon and commas, and keeps the linters it names. A
// trailing comma does not undo a listed suppression.
var nolint = regexp.MustCompile(`(?i)^nolint(?:\s*:\s*([a-z0-9_-]+(?:\s*,\s*[a-z0-9_-]+)*)(?:\s*,)?)?(?:\s|//|$)`)

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if reason := reasonFor(comment.Text); reason != "" {
					pass.Report(analysis.Diagnostic{Pos: comment.Pos(), Category: Name, Message: reason})
				}
			}
		}
	}
	return nil, nil
}

// reasonFor is why the comment with this text, markers included, suppresses
// the import rules, or "" when it does not. A comment that names no linter,
// or names all, suppresses every rule and so these too.
func reasonFor(comment string) string {
	text := strings.TrimPrefix(strings.TrimPrefix(comment, "//"), "/*")
	m := nolint.FindStringSubmatch(strings.TrimSpace(strings.TrimSuffix(text, "*/")))
	if m == nil {
		return ""
	}
	if m[1] == "" {
		return reasonBlanket
	}
	reason := ""
	for name := range strings.SplitSeq(m[1], ",") {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "all":
			return reasonBlanket
		case "depguard":
			reason = reasonImports
		}
	}
	return reason
}
