package domain

import (
	"context"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func Initialize(ctx context.Context, project port.Project) port.Failure {
	var stacks port.Stacks
	failure := project.Visit(ctx, func(name string) bool {
		dot := strings.LastIndexByte(name, '.')
		if dot < 0 {
			return true
		}
		switch strings.ToLower(name[dot:]) {
		case ".go":
			stacks.Go = true
		case ".ts", ".tsx", ".mts", ".cts":
			stacks.TypeScript = true
		case ".md", ".markdown", ".mdx", ".rst", ".adoc", ".asciidoc", ".txt":
			stacks.Prose = true
		}
		return !stacks.Go || !stacks.TypeScript || !stacks.Prose
	})
	if failure != nil {
		return failure
	}
	if ctx.Err() != nil {
		return port.Cancelled{}
	}
	if stacks == (port.Stacks{}) {
		return port.Unsupported{}
	}
	return project.Configure(ctx, stacks)
}
