// Package comments is the first rule, a Go comment may only be one a tool reads: start with this
// file, the go/analysis pass, and its fixtures testdata/src/catch (must catch) and
// testdata/src/leave (must leave), run by comments_test.go.
//
// Code explains itself and tests carry the why, so a doc comment is no exception, and neither is
// a comment that says why. The slice is internal/slices/comments.
//
// The comments a tool reads, and so the ones left alone, are the //go:
// directives (a build constraint is one) and the line directives, //nolint:
// with a linter and a reason after it, the marker of a generated file, a
// mutation annotation, cgo preambles, cgo export directives, example output
// directives and the //sumtype:decl declaration read by gochecksumtype. License headers and
// source attribution notices are also preserved. A decision comment is read too:
// a header of consecutive lines decision: <slug> (<date>): <the decision>, said: "<words>" and
// rejected: <alternative>, or one line ending in no check: <why>. An incomplete one is reported
// with the part it lacks. The Analyzer reports every
// other comment at its start.
//
// Scenarios are in features/comments.feature.
package comments

import (
	"go/ast"
	"go/build/constraint"
	"go/doc"
	"go/token"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"golang.org/x/tools/go/analysis"
)

// Name is the rule's name, the Category of each finding and the word that
// follows its position in a line of output.
const Name = "comments"

const (
	reasonUnread   = "no tool reads this comment: let the code explain itself and a test carry the why"
	reasonNolint   = "a //nolint comment must name its linter and give a reason after it"
	mutationOpen   = "// itos-cc mutation:"
	mutationClose  = "// end itos-cc mutation"
	nolintPrefix   = "//nolint"
	generatedStart = "// Code generated "
	generatedEnd   = " DO NOT EDIT."
)

// Analyzer reports each comment no tool reads. It needs no type information.
var Analyzer = &analysis.Analyzer{
	Name: Name,
	Doc:  "report Go comments that no tool reads",
	Run:  run,
}

var nolintLinters = regexp.MustCompile(`^//nolint:[A-Za-z0-9_-]+(?:,[A-Za-z0-9_-]+)*(\s.*)?$`)

const sourceProject = `(?:\bitos(?:-cc|-container|-template)?\b|(?:[\w.-]+/)+[\w.-]+)`

var sourceAttribution = regexp.MustCompile(`(?i)\b(?:(?:adapted|copied|derived|harvested|ported|taken)\s+` +
	`(?:with\s+the\s+owner's\s+permission\s+(?:\([^)]*\)\s+)?)?from|based\s+on)\s+` +
	`(?:the\s+owner's\s+)?(?:https?://)?` + sourceProject +
	`|\bfollows?\s+` + sourceProject + `'s\s+[\w-]+\s+design\b`)

func run(pass *analysis.Pass) (any, error) {
	Report(pass.Fset, pass.Files, pass.Report)
	return nil, nil
}

// Report gives each finding of the rule in files to report, in the order of
// the files and of each file's comments.
func Report(fset *token.FileSet, files []*ast.File, report func(analysis.Diagnostic)) {
	for _, file := range files {
		testFile := strings.HasSuffix(fset.PositionFor(file.Package, false).Filename, "_test.go")
		for _, d := range findings(file, testFile) {
			report(d)
		}
	}
}

func findings(file *ast.File, testFile bool) []analysis.Diagnostic {
	header := licenseHeader(file)
	cgo := cgoComments(file)
	var outputs map[*ast.CommentGroup]bool
	if testFile {
		outputs = exampleOutputs(file)
	}
	var out []analysis.Diagnostic
	for _, group := range file.Comments {
		if group == header || outputs[group] || sourceAttribution.MatchString(group.Text()) {
			continue
		}
		if reason, judged := decisionVerdict(group); judged {
			if reason != "" {
				for _, c := range group.List {
					out = append(out, diagnostic(c.Slash, reason))
				}
			}
			continue
		}
		annotation := false
		for _, c := range group.List {
			if cgo[c] {
				continue
			}
			if group.End() < file.Package && constraint.IsPlusBuild(c.Text) {
				continue
			}
			if strings.HasPrefix(c.Text, mutationOpen) {
				annotation = true
			}
			if annotation {
				annotation = c.Text != mutationClose
				continue
			}
			if reason := judge(c); reason != "" {
				out = append(out, diagnostic(c.Slash, reason))
			}
		}
	}
	return out
}

func exampleOutputs(file *ast.File) map[*ast.CommentGroup]bool {
	outputs := make(map[*ast.CommentGroup]bool)
	for _, example := range doc.Examples(file) {
		if example.Output == "" && !example.EmptyOutput {
			continue
		}
		body, ok := example.Code.(*ast.BlockStmt)
		if !ok {
			// go/doc uses the entire file as Code for a standalone example
			// with helper declarations. Find the example's own body.
			index := slices.IndexFunc(file.Decls, func(decl ast.Decl) bool {
				fn, ok := decl.(*ast.FuncDecl)
				return ok && fn.Name.Name == "Example"+example.Name && fn.Recv == nil &&
					fn.Type.Params.NumFields() == 0 && fn.Type.Results.NumFields() == 0 && fn.Body != nil
			})
			body = file.Decls[index].(*ast.FuncDecl).Body
		}
		// go/doc reads output from the last comment group inside the body.
		end := sort.Search(len(file.Comments), func(i int) bool {
			return file.Comments[i].End() > body.End()
		})
		outputs[file.Comments[end-1]] = true
	}
	return outputs
}

func licenseHeader(file *ast.File) *ast.CommentGroup {
	for _, group := range file.Comments {
		if group.End() >= file.Package {
			break
		}
		if !slices.ContainsFunc(group.List, func(c *ast.Comment) bool {
			return !constraint.IsGoBuild(c.Text) && !constraint.IsPlusBuild(c.Text) && !isGeneratedMarker(c.Text)
		}) {
			continue
		}
		if isLicense(group) {
			return group
		}
		break
	}
	return nil
}

func cgoComments(file *ast.File) map[*ast.Comment]bool {
	comments := make(map[*ast.Comment]bool)
	importsC := false
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range group.Specs {
			imp, ok := spec.(*ast.ImportSpec)
			if !ok || imp.Path.Value != `"C"` {
				continue
			}
			importsC = true
			doc := imp.Doc
			if doc == nil && len(group.Specs) == 1 {
				doc = group.Doc
			}
			if doc != nil {
				for _, comment := range doc.List {
					comments[comment] = true
				}
			}
		}
	}
	if importsC {
		for _, decl := range file.Decls {
			if directive := cgoExport(decl); directive != nil {
				comments[directive] = true
			}
		}
	}
	return comments
}

func cgoExport(decl ast.Decl) *ast.Comment {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok || fn.Doc == nil {
		return nil
	}
	for _, c := range fn.Doc.List {
		if name, export := strings.CutPrefix(c.Text, "//export "); export {
			if strings.TrimSpace(name) == fn.Name.Name {
				return c
			}
			break
		}
	}
	return nil
}

func diagnostic(pos token.Pos, reason string) analysis.Diagnostic {
	return analysis.Diagnostic{Pos: pos, Category: Name, Message: reason}
}

func judge(c *ast.Comment) string {
	text := c.Text
	switch {
	case strings.HasPrefix(text, "//go:"), strings.HasPrefix(text, "//line "), strings.HasPrefix(text, "/*line "):
		return ""
	case text == "//sumtype:decl":
		return ""
	case strings.HasPrefix(text, nolintPrefix):
		if hasReason(text) {
			return ""
		}
		return reasonNolint
	case isGeneratedMarker(text):
		return ""
	}
	return reasonUnread
}

func isGeneratedMarker(text string) bool {
	return strings.HasPrefix(text, generatedStart) && strings.HasSuffix(text, generatedEnd)
}

func hasReason(text string) bool {
	m := nolintLinters.FindStringSubmatch(text)
	if m == nil {
		return false
	}
	reason := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m[1]), "//"))
	return reason != ""
}

func isLicense(group *ast.CommentGroup) bool {
	text := strings.ToLower(group.Text())
	return strings.Contains(text, "license") || strings.Contains(text, "licence") || strings.Contains(text, "copyright")
}

const (
	reasonDecisionForm = "a decision comment starts with decision: <slug> (<YYYY-MM-DD>): <the decision>"
	reasonNoSaid       = `a decision header needs a said: "<the maintainer's words>" line after the decision`
	reasonNoRejected   = "a decision header needs a rejected: <an alternative> line after the said: line"
	reasonNoCheck      = "a decision comment at one line needs a no check: <why no check can enforce it> reason; a header above its check needs said: and rejected: lines"
)

var (
	decisionLine = regexp.MustCompile(`^decision: ([a-z0-9]+(?:-[a-z0-9]+)*) \((\d{4}-\d{2}-\d{2})\): (\S.*)$`)
	noCheckLine  = regexp.MustCompile(`^\S.*\. no check: \S.*$`)
)

// decisionVerdict judges a comment group that may be a decision comment. It
// returns judged false for a group whose first line is no decision line, and
// otherwise the reason to report on each of its comments, empty when the group
// is a header or an exception the rule leaves.
func decisionVerdict(group *ast.CommentGroup) (reason string, judged bool) {
	lines := commentLines(group)
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "decision:") {
		return "", false
	}
	m := decisionLine.FindStringSubmatch(lines[0])
	if m == nil {
		return reasonDecisionForm, true
	}
	if _, err := time.Parse(time.DateOnly, m[2]); err != nil {
		return reasonDecisionForm, true
	}
	said := -1
	for i, line := range lines[1:] {
		if strings.HasPrefix(line, `said: "`) {
			said = i + 1
			break
		}
	}
	switch {
	case said < 0:
		if len(group.List) == 1 && len(lines) == 1 {
			if noCheckLine.MatchString(m[3]) {
				return "", true
			}
			return reasonNoCheck, true
		}
		return reasonNoSaid, true
	case !hasRejected(lines[said+1:]):
		return reasonNoRejected, true
	}
	return "", true
}

func hasRejected(lines []string) bool {
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, "rejected:"); ok && strings.TrimSpace(rest) != "" {
			return true
		}
	}
	return false
}

func commentLines(group *ast.CommentGroup) []string {
	var lines []string
	for _, c := range group.List {
		text := c.Text
		if rest, ok := strings.CutPrefix(text, "//"); ok {
			lines = append(lines, strings.TrimSpace(rest))
			continue
		}
		text = strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/")
		for line := range strings.SplitSeq(text, "\n") {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}
