package plugin

import (
	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"

	"github.com/donvargaxdev/anti-slop-lint/clockpoll"
	"github.com/donvargaxdev/anti-slop-lint/comments"
	"github.com/donvargaxdev/anti-slop-lint/conditions"
	"github.com/donvargaxdev/anti-slop-lint/funclen"
	"github.com/donvargaxdev/anti-slop-lint/recursion"
	"github.com/donvargaxdev/anti-slop-lint/suppressions"
	"github.com/donvargaxdev/anti-slop-lint/unitslast"
)

func init() {
	register.Plugin("anti-slop", func(any) (register.LinterPlugin, error) {
		return lint{}, nil
	})
}

type lint struct{}

func (lint) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{
		clockpoll.Analyzer,
		comments.Analyzer,
		conditions.Analyzer,
		funclen.Analyzer,
		recursion.Analyzer,
		suppressions.Analyzer,
		unitslast.Analyzer,
	}, nil
}

func (lint) GetLoadMode() string { return register.LoadModeTypesInfo }
