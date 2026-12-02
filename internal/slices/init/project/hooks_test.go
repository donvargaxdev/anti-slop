package project

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

const hooksFile = ".anti-slop/hooks.gitconfig"

// hooksStacks is the stacks of a project that has the Git hooks and no language.
// It sets Hooks by name: a field is looked up where a literal would not build
// before the field exists.
func hooksStacks(t *testing.T) port.Stacks {
	t.Helper()
	var stacks port.Stacks
	hooks := reflect.ValueOf(&stacks).Elem().FieldByName("Hooks")
	if !hooks.IsValid() {
		t.Fatal("port.Stacks has no Hooks field for the Git hooks")
	}
	hooks.Set(reflect.New(hooks.Type().Elem()))
	return stacks
}

func skipWithoutPermissions(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not stop this user")
	}
}

func TestConfigureReportsUnreadableHooksFile(t *testing.T) {
	skipWithoutPermissions(t)
	dir := t.TempDir()
	folder := filepath.Join(dir, ".anti-slop")
	if err := os.Mkdir(folder, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o750) })
	var failed port.Failed
	if failure := (Disk{dir: dir}).Configure(t.Context(), hooksStacks(t)); !errors.As(failure, &failed) {
		t.Errorf("Configure returned %v, want a failure", failure)
	}
}

func TestConfigureReportsHooksFileThatCannotBeReplaced(t *testing.T) {
	skipWithoutPermissions(t)
	dir := t.TempDir()
	stacks := hooksStacks(t)
	if failure := (Disk{dir: dir}).Configure(t.Context(), stacks); failure != nil {
		t.Fatalf("first Configure returned %v, want success", failure)
	}
	folder := filepath.Join(dir, ".anti-slop")
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(hooksFile)), []byte("# stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o750) })
	var failed port.Failed
	if failure := (Disk{dir: dir}).Configure(t.Context(), stacks); !errors.As(failure, &failed) {
		t.Errorf("Configure returned %v, want a failure", failure)
	}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestConfigureIncludesHooksFileOnlyAtTopOfWorkTree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	top := t.TempDir()
	gitIn(t, top, "init", "-q")
	nested := filepath.Join(top, "nested")
	if err := os.Mkdir(nested, 0o750); err != nil {
		t.Fatal(err)
	}
	stacks := hooksStacks(t)
	if failure := (Disk{dir: nested}).Configure(t.Context(), stacks); failure != nil {
		t.Fatalf("Configure in a subdirectory returned %v, want success", failure)
	}
	if _, err := os.Lstat(filepath.Join(nested, filepath.FromSlash(hooksFile))); err != nil {
		t.Errorf("Configure left the hooks file unwritten: %v", err)
	}
	if got := includePaths(t, top); len(got) != 0 {
		t.Errorf("Configure in a subdirectory included %q, want nothing", got)
	}
	for range 2 {
		if failure := (Disk{dir: top}).Configure(t.Context(), stacks); failure != nil {
			t.Fatalf("Configure at the top returned %v, want success", failure)
		}
	}
	if got := includePaths(t, top); len(got) != 1 {
		t.Errorf("Configure included %q, want the hooks file once", got)
	}
}

// includePaths is the include.path values of the repository's local configuration;
// Git exits 1 when there are none.
func includePaths(t *testing.T, dir string) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "config", "--local", "--get-all", "include.path").Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		t.Fatal(err)
	}
	return strings.Fields(string(out))
}

// linkedWorktree is a repository with one commit and a linked work tree of it.
func linkedWorktree(t *testing.T) (main, linked string) {
	t.Helper()
	main = t.TempDir()
	gitIn(t, main, "init", "-q")
	gitIn(t, main, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "start")
	linked = filepath.Join(t.TempDir(), "wt")
	gitIn(t, main, "worktree", "add", "-q", "--detach", linked)
	return main, linked
}

func TestConfigureIncludesInLinkedWorktreeOnlyForThatWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	main, linked := linkedWorktree(t)
	stacks := hooksStacks(t)
	for range 2 {
		if failure := (Disk{dir: linked}).Configure(t.Context(), stacks); failure != nil {
			t.Fatalf("Configure in a linked work tree returned %v, want success", failure)
		}
	}
	if got := includePaths(t, main); len(got) != 0 {
		t.Errorf("the shared local configuration took include.path %q, want none", got)
	}
	out := gitIn(t, linked, "config", "--worktree", "--get-all", "include.path")
	if got := strings.Fields(out); len(got) != 1 || !strings.HasSuffix(got[0], "/"+hooksFile) {
		t.Errorf("the work tree's include.path is %q, want the hooks file once", got)
	}
	if got := gitIn(t, main, "config", "--local", "extensions.worktreeConfig"); strings.TrimSpace(got) != "true" {
		t.Errorf("extensions.worktreeConfig is %q, want true", got)
	}
}

func TestConfigureLeavesBareRepositoryWorktreeUnincluded(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	main, linked := linkedWorktree(t)
	gitIn(t, main, "config", "--local", "core.bare", "true")
	if failure := (Disk{dir: linked}).Configure(t.Context(), hooksStacks(t)); failure != nil {
		t.Fatalf("Configure returned %v, want success", failure)
	}
	if _, err := os.Lstat(filepath.Join(linked, filepath.FromSlash(hooksFile))); err != nil {
		t.Errorf("Configure left the hooks file unwritten: %v", err)
	}
	if got := includePaths(t, main); len(got) != 0 {
		t.Errorf("a bare repository took include.path %q, want none", got)
	}
	cmd := exec.Command("git", "-C", main, "config", "--local", "extensions.worktreeConfig")
	if out, err := cmd.Output(); err == nil {
		t.Errorf("extensions.worktreeConfig is %q, want unset", out)
	}
}
