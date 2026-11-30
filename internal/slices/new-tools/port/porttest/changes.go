package porttest

import (
	"context"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
)

type Changes struct {
	Base     string
	Snapshot port.Snapshot
}

func (c Changes) Read(ctx context.Context, base, decisionsDir string) (port.Snapshot, port.Failure) {
	if ctx.Err() != nil {
		return port.Snapshot{}, &port.Cancelled{}
	}
	if base != c.Base {
		return port.Snapshot{}, &port.Unavailable{}
	}
	result := port.Snapshot{BaseGo: c.Snapshot.BaseGo}
	for _, file := range c.Snapshot.Added {
		if strings.HasPrefix(file.Path, "tools/") || strings.HasPrefix(file.Path, decisionsDir+"/") {
			result.Added = append(result.Added, file)
		}
	}
	return result, nil
}
