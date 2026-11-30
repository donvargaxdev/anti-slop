package porttest

import (
	"context"
	"path"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
)

type Changes struct {
	Base   string
	Before []port.File
	Head   []port.File
}

func (c Changes) Read(ctx context.Context, base, decisionsDir string) (port.Snapshot, port.Failure) {
	if ctx.Err() != nil {
		return port.Snapshot{}, &port.Cancelled{}
	}
	if base != c.Base {
		return port.Snapshot{}, &port.Unavailable{}
	}
	paths := make(map[string]bool, len(c.Before))
	for _, file := range c.Before {
		paths[file.Path] = true
	}
	var result port.Snapshot
	directories := make(map[string]bool)
	for _, file := range c.Head {
		if paths[file.Path] {
			continue
		}
		tool := strings.HasPrefix(file.Path, "tools/")
		goSource := toolGo(file.Path)
		decision := strings.HasPrefix(file.Path, decisionsDir+"/") && strings.HasSuffix(file.Path, ".md")
		if goSource || (tool && file.Executable) || decision {
			result.Added = append(result.Added, file)
		}
		if goSource && file.Package == "main" {
			directories[path.Dir(file.Path)] = true
		}
	}
	for _, file := range c.Before {
		if toolGo(file.Path) && directories[path.Dir(file.Path)] {
			result.BaseGo = append(result.BaseGo, file)
		}
	}
	return result, nil
}

func toolGo(filename string) bool {
	name := path.Base(filename)
	return strings.HasPrefix(filename, "tools/") && strings.HasSuffix(name, ".go") &&
		!strings.HasSuffix(name, "_test.go") && !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".")
}
