package config_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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
