package project

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestGoModAndPackagesReportUnavailableProjectDirectory(t *testing.T) {
	disk := Disk{dir: filepath.Join(t.TempDir(), "absent")}
	_, gomod := disk.GoMod(t.Context())
	_, packages := disk.Packages(t.Context())
	for operation, failure := range map[string]port.Failure{"go.mod": gomod, "packages": packages} {
		var failed port.Failed
		if !errors.As(failure, &failed) || !strings.Contains(failed.Detail, disk.dir) {
			t.Errorf("%s returned %v, want a failure naming %s", operation, failure, disk.dir)
		}
	}
}

func TestPackageDirectoriesReportFilesystemError(t *testing.T) {
	dirs, err := packageDirectories(t.Context(), os.DirFS(filepath.Join(t.TempDir(), "absent")))
	if !errors.Is(err, fs.ErrNotExist) || len(dirs) != 0 {
		t.Errorf("packageDirectories = %v, %v, want no directory and a missing directory error", dirs, err)
	}
}
