// The binary driver: anti-slop is a black box here. Each scenario gets
// a scratch folder in a temporary directory, runs the binary TestFeatures
// built from this tree in it, and reads its exit code and its output.
// Nothing here imports or reads anti-slop's code, so the steps judge
// it by its command line alone. Harvested from itos's (github.com/donvargax/
// itos, features/steps_test.go) and the owner's itos-template's.
package features

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// binary is the Driver over the built program.
type binary struct {
	bin string
	dir string
}

var _ Driver = (*binary)(nil)

// Setup makes the scenario's scratch folder.
func (b *binary) Setup() error {
	var err error
	b.dir, err = os.MkdirTemp("", "anti-slop-features-")
	return err
}

// Teardown removes the scratch folder.
func (b *binary) Teardown() { _ = os.RemoveAll(b.dir) }

func (b *binary) Write(name string, data []byte) error {
	path := filepath.Join(b.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Read is a file of the scratch folder.
func (b *binary) Read(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(b.dir, name))
}

// Exec runs words in the scratch folder, in the clean environment, with the folder of each
// program it needs, and of words[0], put on the PATH. A missing one is a toolMissing error.
func (b *binary) Exec(words []string, needs ...string) (Result, error) {
	env := b.env()
	for _, program := range append([]string{words[0]}, needs...) {
		dir, err := programDir(program)
		if err != nil {
			return Result{}, toolMissing{program, err}
		}
		env = setEnv(env, "PATH", dir+string(os.PathListSeparator)+pathOf(env))
	}
	cmd := exec.Command(words[0], words[1:]...)
	cmd.Dir = b.dir
	cmd.Env = env
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		result.Exit = exit.ExitCode()
	default:
		return result, fmt.Errorf("running %s: %w", words[0], err)
	}
	return result, nil
}

// toolMissing is the error of a program the scenario needs and the machine lacks. The steps
// read it by its method alone, so the driver and the steps share no name.
type toolMissing struct {
	program string
	cause   error
}

func (e toolMissing) Error() string {
	return "a program the scenario runs is not available: " + e.program + ": " + e.cause.Error()
}
func (toolMissing) ToolMissing() {}

// programDir is the folder of the program called name: the one the PATH has, and else the one
// mise installed from the lock init wrote (mise install --locked), which the CI jobs run before
// these scenarios.
func programDir(name string) (string, error) {
	if found, err := exec.LookPath(name); err == nil {
		return filepath.Dir(found), nil
	}
	root, err := moduleRoot()
	if err != nil {
		return "", err
	}
	cmd := exec.Command("mise", "which", name)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return filepath.Dir(strings.TrimSpace(string(out))), nil
}

func (b *binary) Mkdir(name string) error { return os.Mkdir(filepath.Join(b.dir, name), 0o755) }

// Run runs anti-slop in the scratch folder, in the clean environment
// with the run's variables set as given.
func (b *binary) Run(r Run) (Result, error) {
	env := b.env()
	for _, v := range r.Env {
		env = setEnv(env, v.Name, v.Value)
	}
	cmd := exec.Command(b.bin, r.Args...)
	cmd.Dir = b.dir
	cmd.Env = env
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		result.Exit = exit.ExitCode()
	default:
		return result, fmt.Errorf("running %s: %w", b.bin, err)
	}
	return result, nil
}

// The folder holding go.mod, above the working directory go test gives.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the working directory")
		}
		dir = parent
	}
}

// The environment every command runs in: the caller's, less what would make
// git or anti-slop read anything but the scratch folder (a hook's
// GIT_DIR, the caller's ANTI_SLOP_ settings, CI's), and less itos-cc's
// ITOS_CC_ variables, the pinned mutation tool's, with no global or system git
// config and a fixed identity. The PATH is the caller's, unchanged.
func (b *binary) env() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "GIT_") || strings.HasPrefix(name, "ITOS_CC_") ||
			strings.HasPrefix(name, "ANTI_SLOP_") || strings.HasPrefix(name, "GITHUB_") ||
			strings.HasPrefix(name, "GH_") || name == "CI" {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=anti-slop features",
		"GIT_AUTHOR_EMAIL=features@localhost",
		"GIT_COMMITTER_NAME=anti-slop features",
		"GIT_COMMITTER_EMAIL=features@localhost",
	)
}

// setEnv is env with the variable name, in any case, set to value.
func setEnv(env []string, name, value string) []string {
	var out []string
	for _, kv := range env {
		if n, _, _ := strings.Cut(kv, "="); !strings.EqualFold(n, name) {
			out = append(out, kv)
		}
	}
	return append(out, name+"="+value)
}
