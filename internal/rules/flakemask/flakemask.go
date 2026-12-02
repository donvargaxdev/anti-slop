// Package flakemask reports test code that hides a flaky failure: a loop that
// retries until a call succeeds, and a skip keyed on an error.
package flakemask

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const name = "flakemask"

var Analyzer = &analysis.Analyzer{
	Name: name,
	Doc:  "report test loops that retry until a call succeeds and test skips keyed on an error",
	Run:  run,
}

var errorType = types.Universe.Lookup("error").Type()

var skipMethods = map[string]bool{"Skip": true, "Skipf": true, "SkipNow": true}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.PositionFor(file.Pos(), false).Filename, "_test.go") {
			check(pass, file)
		}
	}
	return nil, nil
}

func check(pass *analysis.Pass, file *ast.File) {
	walk(file, func(node ast.Node, ancestors []ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.ForStmt:
			reportRetry(pass, stmt, stmt.Body, ancestors)
		case *ast.RangeStmt:
			reportRetry(pass, stmt, stmt.Body, ancestors)
		case *ast.CallExpr:
			if isSkip(pass, stmt) && keyedOnError(pass, stmt, ancestors) {
				pass.Report(analysis.Diagnostic{Pos: stmt.Pos(), Category: name, Message: "Skip is keyed on an error"})
			}
		}
		return true
	})
}

// walk visits every node under root with the nodes that enclose it, nearest
// last. A visit that returns false leaves that node's children alone.
func walk(root ast.Node, visit func(node ast.Node, ancestors []ast.Node) bool) {
	var stack []ast.Node
	ast.Inspect(root, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		if !visit(node, stack) {
			return false
		}
		stack = append(stack, node)
		return true
	})
}

func reportRetry(pass *analysis.Pass, loop ast.Node, body *ast.BlockStmt, ancestors []ast.Node) {
	label := ""
	if len(ancestors) > 0 {
		if labeled, ok := ancestors[len(ancestors)-1].(*ast.LabeledStmt); ok {
			label = labeled.Label.Name
		}
	}
	if retriesUntilSuccess(pass, body, label) {
		pass.Report(analysis.Diagnostic{Pos: loop.Pos(), Category: name, Message: "loop retries until a call succeeds"})
	}
}

// retriesUntilSuccess finds an if in the loop body, outside any nested loop or
// function literal, that leaves the loop when an error equals nil.
func retriesUntilSuccess(pass *analysis.Pass, body *ast.BlockStmt, label string) bool {
	found := false
	walk(body, func(node ast.Node, ancestors []ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.FuncLit, *ast.ForStmt, *ast.RangeStmt:
			return false
		case *ast.IfStmt:
			found = found || comparesErrorWithNil(pass, stmt.Cond, token.EQL) && leavesLoop(stmt.Body, ancestors, label)
		}
		return !found
	})
	return found
}

// leavesLoop is whether the block returns, or breaks the loop that the label
// names or, with no label, the nearest one.
func leavesLoop(block *ast.BlockStmt, enclosing []ast.Node, label string) bool {
	found := false
	walk(block, func(node ast.Node, ancestors []ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
		case *ast.BranchStmt:
			found = found || stmt.Tok == token.BREAK && breaksLoop(stmt, slices.Concat(enclosing, ancestors), label)
		}
		return !found
	})
	return found
}

func breaksLoop(stmt *ast.BranchStmt, ancestors []ast.Node, label string) bool {
	if stmt.Label != nil {
		return stmt.Label.Name == label
	}
	for _, ancestor := range ancestors {
		switch ancestor.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			return false
		}
	}
	return true
}

func isSkip(pass *analysis.Pass, call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	method, ok := pass.TypesInfo.Uses[selector.Sel].(*types.Func)
	if !ok || method.Pkg() == nil {
		return false
	}
	return method.Pkg().Path() == "testing" && skipMethods[method.Name()]
}

// keyedOnError is whether the call sits in a branch of an if in the same
// function whose condition compares an error with nil.
func keyedOnError(pass *analysis.Pass, call *ast.CallExpr, ancestors []ast.Node) bool {
	var child ast.Node = call
	for i := len(ancestors) - 1; i >= 0; i-- {
		switch stmt := ancestors[i].(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.IfStmt:
			inBranch := child == ast.Node(stmt.Body) || child == ast.Node(stmt.Else)
			if inBranch && (comparesErrorWithNil(pass, stmt.Cond, token.EQL) || comparesErrorWithNil(pass, stmt.Cond, token.NEQ)) {
				return true
			}
		}
		child = ancestors[i]
	}
	return false
}

// comparesErrorWithNil is whether the condition, or an operand of its && and
// || chain, compares an error with nil using op.
func comparesErrorWithNil(pass *analysis.Pass, cond ast.Expr, op token.Token) bool {
	found := false
	walk(cond, func(node ast.Node, _ []ast.Node) bool {
		switch expr := node.(type) {
		case *ast.ParenExpr:
			return true
		case *ast.BinaryExpr:
			found = found || expr.Op == op && errorAgainstNil(pass, expr)
			return expr.Op == token.LAND || expr.Op == token.LOR
		}
		return false
	})
	return found
}

func errorAgainstNil(pass *analysis.Pass, expr *ast.BinaryExpr) bool {
	operand, other := expr.X, expr.Y
	if isNil(pass, operand) {
		operand, other = other, operand
	}
	operandType := pass.TypesInfo.TypeOf(operand)
	return isNil(pass, other) && operandType != nil && types.Implements(operandType, errorType.Underlying().(*types.Interface))
}

func isNil(pass *analysis.Pass, expr ast.Expr) bool {
	typed, ok := pass.TypesInfo.Types[expr]
	return ok && typed.IsNil()
}
