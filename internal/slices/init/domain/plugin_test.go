package domain

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestInitializeRegistersUnitsLast(t *testing.T) {
	bin := initBinary(t)
	project := t.TempDir()
	writeInitFile(t, project, "fixture.go", []byte("package fixture\n"), 0o600)
	code, stdout, stderr := invokeInit(t, bin, project)
	if code != 0 {
		t.Fatalf("init exited %d, want 0; stdout %s, stderr %s", code, stdout, stderr)
	}

	plugin := filepath.Join(project, ".anti-slop", "go")
	writeInitFile(t, plugin, "unitslast_plugin_test.go", []byte(unitsLastPluginTest), 0o600)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "-count=1", "-run", "^TestUnitsLastFinding$", ".")
	cmd.Dir = plugin
	cmd.Env = append(cmd.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("test generated Go plugin: %v\n%s", err, out)
	}
}

const unitsLastPluginTest = `package plugin

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestUnitsLastFinding(t *testing.T) {
	analyzers, err := (lint{}).BuildAnalyzers()
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool {
		return a.Name == "unitslast"
	})
	if index < 0 {
		t.Fatal("generated Go plugin does not register unitslast")
	}
	source := "package fixture\nvar msTimeout = 1\nvar timeoutMS = 2\n"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "fixture.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Defs: make(map[*ast.Ident]types.Object)}
	if _, err := new(types.Config).Check("fixture", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	var diagnostics []analysis.Diagnostic
	_, err = analyzers[index].Run(&analysis.Pass{
		TypesInfo: info,
		Report: func(d analysis.Diagnostic) { diagnostics = append(diagnostics, d) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 1 || diagnostics[0].Message != "move ms to the end of msTimeout" ||
		fset.Position(diagnostics[0].Pos).Line != 2 {
		t.Fatalf("wanted one unitslast finding on msTimeout, got %+v", diagnostics)
	}
}
`
