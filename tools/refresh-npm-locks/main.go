// Command refresh-npm-locks resolves the npm tools that init pins against the live registry
// and rewrites the locks under internal/slices/init/project/templates/npm. Run it from the
// repository root, with mise and the registry available, after changing a pin.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/project"
)

func main() {
	if err := project.RefreshNPMLocks(context.Background(), "internal/slices/init/project/templates/npm"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
