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
// source attribution notices are also preserved. The Analyzer reports every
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
