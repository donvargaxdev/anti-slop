// Package clockpoll reports tests that poll the wall clock: a loop whose condition reads the
// time, or that waits on a time.After deadline. Start with this file and its catch and leave fixtures.
//
// The command is internal/slices/clockpoll/command, over the shared typed analyzer adapter.
// Scenarios are in features/clockpoll.feature. Run `go test ./internal/rules/clockpoll/...` and
// `go test ./cmd/anti-slop -run Clockpoll`.
package clockpoll

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const name = "clockpoll"

var Analyzer = &analysis.Analyzer{
	Name: name,
	Doc:  "report test loops that read the wall clock in their condition or wait on a time.After deadline",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if !strings.HasSuffix(pass.Fset.PositionFor(file.Pos(), false).Filename, "_test.go") {
			continue
		}
		deadlines := afterVariables(pass.TypesInfo, file)
		for node := range ast.Preorder(file) {
			loop, ok := node.(*ast.ForStmt)
			if !ok {
				continue
			}
			if reason := pollReason(pass.TypesInfo, deadlines, loop); reason != "" {
				pass.Report(analysis.Diagnostic{Pos: loop.For, Category: name, Message: reason})
			}
		}
	}
	return nil, nil
}

func pollReason(info *types.Info, deadlines map[types.Object]bool, loop *ast.ForStmt) string {
	if loop.Cond != nil {
		if fn := clockRead(info, loop.Cond); fn != "" {
			return "loop condition polls the wall clock with time." + fn
		}
	}
	// A loop with an initializer or a post statement is bounded by a counter.
	if loop.Init == nil && loop.Post == nil && waitsOnAfter(info, deadlines, loop.Body) {
		return "loop waits on a time.After deadline"
	}
	return ""
}

// clockRead names the first time function the condition calls directly. A
// function literal has its own body and may never run, so it is skipped.
func clockRead(info *types.Info, cond ast.Expr) string {
	found := ""
	ast.Inspect(cond, func(node ast.Node) bool {
		switch expr := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			switch fn := timeFunction(info, expr); fn {
			case "Now", "Since", "Until":
				if found == "" {
					found = fn
				}
			}
		}
		return found == ""
	})
	return found
}

// timeFunction names the package-level function of package time that call
// invokes, or returns "". Methods such as Time.After are not package functions.
func timeFunction(info *types.Info, call *ast.CallExpr) string {
	var ident *ast.Ident
	switch callee := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		ident = callee
	case *ast.SelectorExpr:
		ident = callee.Sel
	default:
		return ""
	}
	fn, ok := info.Uses[ident].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "time" {
		return ""
	}
	if fn.Type().(*types.Signature).Recv() != nil {
		return ""
	}
	return fn.Name()
}

// afterVariables collects the variables a file initializes from time.After.
func afterVariables(info *types.Info, file *ast.File) map[types.Object]bool {
	variables := make(map[types.Object]bool)
	record := func(target ast.Expr, value ast.Expr) {
		call, ok := ast.Unparen(value).(*ast.CallExpr)
		ident, isIdent := target.(*ast.Ident)
		if !ok || !isIdent || timeFunction(info, call) != "After" {
			return
		}
		if object := info.ObjectOf(ident); object != nil {
			variables[object] = true
		}
	}
	for node := range ast.Preorder(file) {
		switch stmt := node.(type) {
		case *ast.AssignStmt:
			if len(stmt.Lhs) != len(stmt.Rhs) {
				continue
			}
			for i := range stmt.Lhs {
				record(stmt.Lhs[i], stmt.Rhs[i])
			}
		case *ast.ValueSpec:
			if len(stmt.Names) != len(stmt.Values) {
				continue
			}
			for i := range stmt.Names {
				record(stmt.Names[i], stmt.Values[i])
			}
		}
	}
	return variables
}

// waitsOnAfter reports whether a select in the loop body, outside any nested
// loop, range loop or function literal, receives from time.After or from a variable
// initialized with it.
func waitsOnAfter(info *types.Info, deadlines map[types.Object]bool, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.FuncLit, *ast.ForStmt, *ast.RangeStmt:
			return false
		case *ast.CommClause:
			if received := received(stmt.Comm); received != nil && isDeadline(info, deadlines, received) {
				found = true
			}
		}
		return !found
	})
	return found
}

// received returns the channel expression a select case receives from.
func received(comm ast.Stmt) ast.Expr {
	var expr ast.Expr
	switch stmt := comm.(type) {
	case *ast.ExprStmt:
		expr = stmt.X
	case *ast.AssignStmt:
		if len(stmt.Rhs) == 1 {
			expr = stmt.Rhs[0]
		}
	}
	if unary, ok := ast.Unparen(expr).(*ast.UnaryExpr); ok && unary.Op == token.ARROW {
		return unary.X
	}
	return nil
}

func isDeadline(info *types.Info, deadlines map[types.Object]bool, channel ast.Expr) bool {
	switch expr := ast.Unparen(channel).(type) {
	case *ast.CallExpr:
		return timeFunction(info, expr) == "After"
	case *ast.Ident:
		return deadlines[info.ObjectOf(expr)]
	}
	return false
}
