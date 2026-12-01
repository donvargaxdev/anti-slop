package config_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/config"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port/porttest"
)

func TestStoreMeetsTheContract(t *testing.T) {
	porttest.Contract(t, func() port.Store { return config.Store{Dir: t.TempDir()} })
}

func TestLoadRefusesWhatTheFormatRefuses(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, port.File), []byte("version: 1\nnope: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, has, failure := config.Store{Dir: dir}.Load(context.Background())
	var invalid port.Invalid
	if !errors.As(failure, &invalid) || len(invalid.Problems) == 0 {
		t.Fatalf("Load = %v, want Invalid naming a problem", failure)
	}
	if has || c.Version != 0 {
		t.Errorf("Load of an invalid file = %+v, has %v, want a zero configuration and none", c, has)
	}
	if got := failure.Error(); got != port.File+" is invalid: nope: is not a key of the format" {
		t.Errorf("Error() = %q", got)
	}
}

func TestLoadAndSaveRefuseWhatIsNotARegularFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, port.File), 0o700); err != nil {
		t.Fatal(err)
	}
	s := config.Store{Dir: dir}
	if _, has, failure := s.Load(context.Background()); has || failure == nil {
		t.Errorf("Load of a folder = has %v, %v, want a failure", has, failure)
	}
	if failure := s.Save(context.Background(), port.Config{Version: port.Version}); failure == nil {
		t.Errorf("Save over a folder = nil, want a failure")
	}
}

func TestStoreFailsOnAMissingFolder(t *testing.T) {
	s := config.Store{Dir: filepath.Join(t.TempDir(), "missing")}
	var failed port.Failed
	if _, _, failure := s.Load(context.Background()); !errors.As(failure, &failed) || failed.Error() == "" {
		t.Errorf("Load = %v, want Failed", failure)
	}
	if failure := s.Save(context.Background(), port.Config{Version: port.Version}); !errors.As(failure, &failed) {
		t.Errorf("Save = %v, want Failed", failure)
	}
}

func TestSaveKeepsAnUnchangedFileUntouched(t *testing.T) {
	dir := t.TempDir()
	s := config.Store{Dir: dir}
	c := port.Config{Version: port.Version, Go: port.Go{Roles: []port.Role{{Name: "cmd", Paths: []string{"cmd/**"}}}}}
	if failure := s.Save(context.Background(), c); failure != nil {
		t.Fatal(failure)
	}
	path := filepath.Join(dir, port.File)
	edited := "# mine\n" + readFile(t, path)
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if failure := s.Save(context.Background(), c); failure != nil {
		t.Fatal(failure)
	}
	if got := readFile(t, path); got != edited {
		t.Errorf("Save of an equal configuration rewrote the file:\n%s", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("folder = %v, %v, want only the configuration", entries, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestFailureMessages(t *testing.T) {
	if got := (port.Cancelled{}).Error(); got != "interrupted" {
		t.Errorf("Cancelled = %q", got)
	}
	if got := (port.Failed{Detail: "x"}).Error(); got != "x" {
		t.Errorf("Failed = %q", got)
	}
}

func TestInvalidMessageJoinsProblems(t *testing.T) {
	got := (port.Invalid{Problems: []string{"a", "b"}}).Error()
	if got != port.File+" is invalid: a; b" {
		t.Errorf("Error() = %q", got)
	}
}

// afterCalls is a context whose Err reports nothing for the first calls and
// the cancellation after them, as an interrupt arriving mid-save does.
type afterCalls struct {
	context.Context
	calls, quiet int
}

func (c *afterCalls) Err() error {
	c.calls++
	if c.calls > c.quiet {
		return context.Canceled
	}
	return nil
}

func TestSaveStopsWhenInterruptedBeforePublishing(t *testing.T) {
	dir := t.TempDir()
	ctx := &afterCalls{Context: context.Background(), quiet: 1}
	failure := config.Store{Dir: dir}.Save(ctx, port.Config{Version: port.Version})
	if failure != (port.Cancelled{}) {
		t.Errorf("Save = %v, want Cancelled", failure)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("folder = %v, %v, want it empty", entries, err)
	}
}

// restrict sets the mode of path for the test, skipping it where a mode
// restricts nobody: root, and Windows, whose access is not set by file modes.
func restrict(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("the user is not restricted by file modes")
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
}

func TestStoreFailsWhereTheFolderRefusesAccess(t *testing.T) {
	cases := []struct {
		name string
		mode os.FileMode
		call func(config.Store) port.Failure
	}{
		{"load of a folder that cannot be searched", 0o400, func(s config.Store) port.Failure {
			_, _, failure := s.Load(context.Background())
			return failure
		}},
		{"save into a folder that cannot be written", 0o500, func(s config.Store) port.Failure {
			return s.Save(context.Background(), port.Config{Version: port.Version})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			restrict(t, dir, tc.mode)
			var failed port.Failed
			if failure := tc.call(config.Store{Dir: dir}); !errors.As(failure, &failed) || failed.Detail == "" {
				t.Errorf("failure = %v, want Failed with a detail", failure)
			}
		})
	}
}

func TestLoadFailsOnAFileThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, port.File)
	if err := os.WriteFile(path, []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	restrict(t, path, 0)
	_, has, failure := config.Store{Dir: dir}.Load(context.Background())
	var failed port.Failed
	if has || !errors.As(failure, &failed) || failed.Detail == "" {
		t.Errorf("Load = has %v, %v, want Failed with a detail", has, failure)
	}
}

func TestSaveReplacesADifferentConfiguration(t *testing.T) {
	s := config.Store{Dir: t.TempDir()}
	first := port.Config{Version: port.Version, Go: port.Go{Roles: []port.Role{{Name: "cmd", Paths: []string{"cmd/**"}}}}}
	second := port.Config{Version: port.Version, Go: port.Go{Roles: []port.Role{{Name: "domain", Paths: []string{"core"}}}}}
	for _, c := range []port.Config{first, second} {
		if failure := s.Save(context.Background(), c); failure != nil {
			t.Fatal(failure)
		}
	}
	got, has, failure := s.Load(context.Background())
	if !has || failure != nil || got.Go.Roles[0].Name != "domain" || len(got.Go.Roles) != 1 {
		t.Errorf("Load = %+v, has %v, %v, want only the second configuration", got, has, failure)
	}
}
