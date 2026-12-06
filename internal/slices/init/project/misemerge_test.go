package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

const (
	miseName  = "mise.toml"
	lockName  = "mise.lock"
	mergeMark = "# anti-slop init: managed by init, which updates it on a later run. Delete this line to make it yours."
)

type mergeRun struct {
	dir   string
	notes strings.Builder
}

func goProject(t *testing.T, files map[string]string) *mergeRun {
	t.Helper()
	run := &mergeRun{dir: t.TempDir()}
	files["fixture.go"] = "package fixture\n"
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(run.dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return run
}

func (r *mergeRun) configure(t *testing.T) {
	t.Helper()
	if err := (Disk{dir: r.dir, Notes: &r.notes}).Configure(t.Context(), port.Stacks{Go: true}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
}

func (r *mergeRun) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestConfigureWritesTheGeneratedMiseFilesIntoAProjectWithNone(t *testing.T) {
	run := goProject(t, map[string]string{})
	run.configure(t)
	generated := ConfigurationWithoutNPMLock(port.Stacks{Go: true})
	if got := run.read(t, miseName); got != string(generated[miseName]) {
		t.Errorf("mise.toml is not what init generates:\n%s", got)
	}
	for _, entry := range []string{mergeMark + "\nmin_version = ", mergeMark + "\n[tasks.lint]\n"} {
		if !strings.Contains(run.read(t, miseName), entry) {
			t.Errorf("mise.toml lacks the entry marked by init: %q", entry)
		}
	}
	if got := run.read(t, lockName); got != string(generated[lockName]) {
		t.Errorf("mise.lock is not what init generates:\n%s", got)
	}
}

func TestConfigureKeepsMiseValuesThatSpanLines(t *testing.T) {
	own := "[tasks.build]\nrun = \"\"\"\n[tasks.lint]\n[tools]\n\"\"\"\ndepends = [\n  [\"a\"],\n  [\"b\"],\n]\n"
	run := goProject(t, map[string]string{miseName: own})
	run.configure(t)
	got := run.read(t, miseName)
	if !strings.Contains(got, own) {
		t.Errorf("the project's task was changed:\n%s", got)
	}
	if strings.Count(got, mergeMark+"\n[tasks.lint]\n") != 1 {
		t.Errorf("init did not add its lint task once, outside the project's string:\n%s", got)
	}
}

func TestConfigureRefusesMiseConfigurationItCannotMergeInto(t *testing.T) {
	for name, own := range map[string]string{
		"inline tools": "tools = { node = \"24\" }\n",
		"dotted tasks": "tasks.lint.run = \"x\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			run := goProject(t, map[string]string{miseName: own})
			err := (Disk{dir: run.dir}).Configure(t.Context(), port.Stacks{Go: true})
			if err == nil || !strings.Contains(err.Error(), "dotted or inline key") {
				t.Errorf("error = %v, want a refusal of the dotted or inline key", err)
			}
			if got := run.read(t, miseName); got != own {
				t.Errorf("mise.toml was changed to %q", got)
			}
		})
	}
}

func TestConfigureNotesWhereTheProjectsMiseDiffers(t *testing.T) {
	own := "[settings]\nlocked = false\n\n[tools]\n\"github:golangci/golangci-lint\" = \"1.0.0\"\n"
	run := goProject(t, map[string]string{miseName: own})
	run.configure(t)
	notes := run.notes.String()
	for _, want := range []string{"kept settings.locked as the project has it: false; init sets true",
		`kept tools.github:golangci/golangci-lint as the project has it: "1.0.0"; init sets "2.14.0"`} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes lack %q:\n%s", want, notes)
		}
	}
	lock := run.read(t, lockName)
	if !strings.Contains(lock, `[[tools."github:reviewdog/reviewdog"]]`) || strings.Contains(lock, `"github:golangci/golangci-lint"`) {
		t.Errorf("the lock does not follow the manifest:\n%s", lock)
	}
}

func TestConfigureLeavesMiseFilesThatNeedNothing(t *testing.T) {
	run := goProject(t, map[string]string{})
	run.configure(t)
	manifest := run.read(t, miseName) + "\n\n"
	if err := os.WriteFile(filepath.Join(run.dir, miseName), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	run.configure(t)
	if got := run.read(t, miseName); got != manifest {
		t.Errorf("init rewrote a mise.toml that already held its entries:\n%q", got)
	}
}

func TestConfigureKeepsAToolTheProjectPinsAsADottedKeyOrTable(t *testing.T) {
	for name, own := range map[string]string{
		"dotted key": "[tools]\n\"github:reviewdog/reviewdog\".version = \"0.20.0\"\n",
		"subtable":   "[tools.\"github:reviewdog/reviewdog\"]\nversion = \"0.20.0\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			run := goProject(t, map[string]string{miseName: own})
			run.configure(t)
			got := run.read(t, miseName)
			if n := strings.Count(got, `"github:reviewdog/reviewdog"`); n != 1 {
				t.Errorf("the tool is set %d times, which is not valid TOML:\n%s", n, got)
			}
			if !strings.Contains(got, "0.20.0") || strings.Contains(got, "0.21.0") {
				t.Errorf("init did not keep the project's pin:\n%s", got)
			}
			if !strings.Contains(run.notes.String(), "kept tools.github:reviewdog/reviewdog") {
				t.Errorf("no note about the kept pin:\n%s", run.notes.String())
			}
		})
	}
}
