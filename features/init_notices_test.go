package features

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	noticesModule = "example.invalid/licapp"
	// noticesDependency is the module whose licence the notices must save.
	noticesDependency = "example.invalid/licdep"
	noticesVersion    = "v1.0.0"
	// noticesTool, noticesSum and noticesModSum are what init pins: the version of
	// go-licenses and the checksums go.sum holds for its module and go.mod.
	noticesTool   = "2.0.1"
	noticesSum    = "h1:ti+9bi5o7DKbeeg5eBb/uZTgsaPNoJaLCh93cRcXsW8="
	noticesModSum = "h1:efibo0EDNGkau6AIMOViGW+rTNPudhxX9rCxtfw5zKE="
	noticesKey    = "go:github.com/google/go-licenses/v2"
	// noticesFolder is where the task saves them.
	noticesFolder = "third_party/licenses"
	// noticesExisting is the project's own attribution file, which init must leave be.
	noticesExisting = "# Third-party notices\n\nWritten by hand, kept as it is.\n"
)

// noticesLicence is the text of the dependency's licence, which the saved folder must hold.
const noticesLicence = `MIT License

Copyright (c) 2026 Licdep Authors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`

var builtLicenses struct {
	once sync.Once
	root string
	bin  string
	err  error
}

// licensesToolDir is the folder of a go-licenses to put on the PATH: the one the PATH has,
// which mise install --locked puts there, and else the pinned module built from the module
// cache or, failing that, fetched from its repository. The fetch checks the module against
// the checksums init pins, so what is built is the pinned tool.
func licensesToolDir(t *testing.T) string {
	t.Helper()
	if found, err := exec.LookPath("go-licenses"); err == nil {
		return filepath.Dir(found)
	}
	builtLicenses.once.Do(func() {
		builtLicenses.root, builtLicenses.bin, builtLicenses.err = buildLicenses(t.Context())
	})
	if builtLicenses.err != nil {
		t.Skipf("go-licenses %s is not on the PATH and cannot be built: %v", noticesTool, builtLicenses.err)
	}
	return builtLicenses.bin
}

// buildLicenses builds the pinned go-licenses in a module of its own, so the project under
// test and this module's go.mod are left alone.
func buildLicenses(ctx context.Context) (string, string, error) {
	dir, err := os.MkdirTemp("", "anti-slop-go-licenses-")
	if err != nil {
		return "", "", err
	}
	module := "module tool\n\ngo 1.27\n\nrequire github.com/google/go-licenses/v2 v" + noticesTool + "\n"
	sums := "github.com/google/go-licenses/v2 v" + noticesTool + " " + noticesSum + "\n" +
		"github.com/google/go-licenses/v2 v" + noticesTool + "/go.mod " + noticesModSum + "\n"
	for name, content := range map[string]string{"go.mod": module, "go.sum": sums} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			return dir, "", err
		}
	}
	var failures []string
	for _, env := range [][]string{nil, {"GOPROXY=direct", "GOSUMDB=off", "GIT_CONFIG_GLOBAL=" + os.DevNull}} {
		cmd := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(dir, "bin", "go-licenses"),
			"github.com/google/go-licenses/v2")
		cmd.Dir = dir
		cmd.Env = append(append(os.Environ(), "GOFLAGS=-mod=mod -modcacherw", "GOWORK=off", "GOTOOLCHAIN=local"), env...)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return dir, filepath.Join(dir, "bin"), nil
		}
		failures = append(failures, fmt.Sprintf("%v\n%s", err, out))
	}
	return dir, "", fmt.Errorf("%s", strings.Join(failures, "\n"))
}

// writeLicenceProxy writes a module proxy, a folder of files, that serves the one release
// of the dependency, with its licence file.
func writeLicenceProxy(t *testing.T, dir string) {
	t.Helper()
	mod := "module " + noticesDependency + "\n\ngo 1.27\n"
	var archive bytes.Buffer
	zipped := zip.NewWriter(&archive)
	for name, content := range map[string]string{
		"go.mod":  mod,
		"dep.go":  "package licdep\n\nfunc Name() string { return \"licdep\" }\n",
		"LICENSE": noticesLicence,
	} {
		w, err := zipped.Create(noticesDependency + "@" + noticesVersion + "/" + name)
		if err == nil {
			_, err = w.Write([]byte(content))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	versions := filepath.Join(dir, filepath.FromSlash(noticesDependency), "@v")
	if err := os.MkdirAll(versions, 0o750); err != nil {
		t.Fatal(err)
	}
	for suffix, content := range map[string][]byte{
		".mod":  []byte(mod),
		".info": []byte(`{"Version":"` + noticesVersion + `","Time":"2026-01-01T00:00:00Z"}`),
		".zip":  archive.Bytes(),
	} {
		if err := os.WriteFile(filepath.Join(versions, noticesVersion+suffix), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeProjectFile(t, versions, "list", noticesVersion+"\n")
}

// noticesProject is a Git-less Go module that imports the licensed dependency, with its
// own THIRD_PARTY_NOTICES.md, and the environment its tools read: a file proxy and a
// module cache of their own, and the PATH with go-licenses on it.
func noticesProject(t *testing.T) (string, []string) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("the generated task is a POSIX shell command")
	}
	world := t.TempDir()
	writeLicenceProxy(t, filepath.Join(world, "proxy"))
	env := []string{
		"GOPROXY=" + fileURL(filepath.Join(world, "proxy")),
		"GOSUMDB=off",
		"GOFLAGS=-modcacherw",
		"GOMODCACHE=" + filepath.Join(world, "modcache"),
		"GOWORK=off",
		"PATH=" + licensesToolDir(t) + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	project := t.TempDir()
	writeProjectFile(t, project, "go.mod", "module "+noticesModule+"\n\ngo 1.27\n")
	writeProjectFile(t, project, "main.go",
		"package main\n\nimport \""+noticesDependency+"\"\n\nfunc main() { _ = licdep.Name() }\n")
	writeProjectFile(t, project, "THIRD_PARTY_NOTICES.md", noticesExisting)
	for _, args := range [][]string{{"mod", "edit", "-require=" + noticesDependency + "@" + noticesVersion}, {"mod", "tidy"}} {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = project
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	return project, env
}

// noticesCommand is the run line of the generated notices task.
func noticesCommand(t *testing.T, project string) string {
	t.Helper()
	_, rest, found := strings.Cut(readProjectFile(t, project, "mise.toml"), "[tasks.notices]\n")
	if !found {
		t.Fatal("mise.toml has no notices task")
	}
	for line := range strings.Lines(rest) {
		if strings.HasPrefix(line, "[") {
			break
		}
		if command, isRun := strings.CutPrefix(strings.TrimSpace(line), "run = "); isRun {
			return strings.Trim(command, `"`)
		}
	}
	t.Fatal("the notices task has no run line")
	return ""
}

// savedFolder is every file under the notices folder, by name, with its contents.
func savedFolder(t *testing.T, project string) map[string]string {
	t.Helper()
	saved := map[string]string{}
	root := filepath.Join(project, filepath.FromSlash(noticesFolder))
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		rel, _ := filepath.Rel(root, path)
		saved[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// pathOf is the PATH an environment sets.
func pathOf(env []string) string {
	for _, entry := range slices.Backward(env) {
		if path, found := strings.CutPrefix(entry, "PATH="); found {
			return path
		}
	}
	return os.Getenv("PATH")
}

// otherGoRoot is a second installation of the Go release running the tests, at a path of its
// own: a copy of its go command beside links to the rest. Its GOROOT is not the one compiled
// into a go-licenses built by the first, as when the project's Go is another release.
func otherGoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	real := strings.TrimSpace(string(out))
	other := t.TempDir()
	entries, err := os.ReadDir(real)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "bin" {
			if err := os.Symlink(filepath.Join(real, entry.Name()), filepath.Join(other, entry.Name())); err != nil {
				t.Skipf("cannot link the Go installation: %v", err)
			}
		}
	}
	if err := os.Mkdir(filepath.Join(other, "bin"), 0o750); err != nil {
		t.Fatal(err)
	}
	command, err := os.ReadFile(filepath.Join(real, "bin", "go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "bin", "go"), command, 0o700); err != nil { //nolint:gosec // an executable copy
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(other, "bin", "go"), "env", "GOROOT")
	cmd.Env = append(os.Environ(), "GOROOT=", "GOTOOLCHAIN=local")
	if got, err := cmd.Output(); err != nil || strings.TrimSpace(string(got)) != other {
		t.Skipf("the copied go command reports GOROOT %q (%v), not %q", got, err, other)
	}
	return other
}

func runNotices(t *testing.T, project string, env []string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "-c", noticesCommand(t, project))
	cmd.Dir = project
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the notices task: %v\n%s", err, out)
	}
}

func TestInitGoLicenceNotices(t *testing.T) {
	bin := rolesBinary(t)
	t.Run("init pins go-licenses and the task saves the dependency's licence", func(t *testing.T) {
		project, env := noticesProject(t)
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || !result.Roles.Notices {
			t.Fatalf("init exited %d with roles %+v, want 0 and the notices task", code, result.Roles)
		}
		requireAll(t, "mise.toml", readProjectFile(t, project, "mise.toml"),
			`"`+noticesKey+`" = "`+noticesTool+`"`, noticesSum, "[tasks.notices]\n",
			"GOROOT=$(go env GOROOT) go-licenses save ./... --save_path "+noticesFolder+" --force --ignore "+noticesModule+"\"\n")
		requireAll(t, "mise.lock", readProjectFile(t, project, "mise.lock"),
			`[[tools."`+noticesKey+`"]]`, `version = "`+noticesTool+`"`)
		if got := readProjectFile(t, project, "THIRD_PARTY_NOTICES.md"); got != noticesExisting {
			t.Errorf("init changed THIRD_PARTY_NOTICES.md:\n%s", got)
		}
		_ = filepath.WalkDir(filepath.Join(project, ".anti-slop"), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if data, _ := os.ReadFile(path); strings.Contains(string(data), "go-licenses") || strings.Contains(entry.Name(), "notices") {
				t.Errorf("init wrote the notices into a script under .anti-slop: %s", path)
			}
			return nil
		})

		runNotices(t, project, env)
		first := savedFolder(t, project)
		licence := ""
		for name, content := range first {
			if strings.HasPrefix(name, noticesDependency+"/") && strings.Contains(content, noticesLicence) {
				licence = name
			}
		}
		if licence == "" {
			t.Errorf("the saved folder holds no licence text of %s: %v", noticesDependency, first)
		}
		runNotices(t, project, env)
		if second := savedFolder(t, project); fmt.Sprint(second) != fmt.Sprint(first) {
			t.Errorf("a second run saved another folder:\n%v\nwant\n%v", second, first)
		}
		if got := readProjectFile(t, project, "THIRD_PARTY_NOTICES.md"); got != noticesExisting {
			t.Errorf("the notices task changed THIRD_PARTY_NOTICES.md:\n%s", got)
		}
	})
	t.Run("the task saves the licence when the project's Go is not the one that built go-licenses", func(t *testing.T) {
		project, env := noticesProject(t)
		if _, code := initRoles(t, bin, project); code != 0 {
			t.Fatalf("init exited %d, want 0", code)
		}
		other := otherGoRoot(t)
		runNotices(t, project, append(env, "PATH="+filepath.Join(other, "bin")+string(os.PathListSeparator)+pathOf(env),
			"GOROOT=", "GOTOOLCHAIN=local"))
		licence := ""
		for name, content := range savedFolder(t, project) {
			if strings.HasPrefix(name, noticesDependency+"/") && strings.Contains(content, noticesLicence) {
				licence = name
			}
		}
		if licence == "" {
			t.Errorf("the saved folder holds no licence text of %s", noticesDependency)
		}
	})
	t.Run("a project without a go.mod gets none of it", func(t *testing.T) {
		project := t.TempDir()
		writeProjectFile(t, project, "main.go", vulnBase)
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || result.Roles.Notices {
			t.Fatalf("init exited %d with roles %+v, want 0 and no notices task", code, result.Roles)
		}
		for _, name := range []string{"mise.toml", "mise.lock"} {
			if got := readProjectFile(t, project, name); strings.Contains(got, "go-licenses") || strings.Contains(got, "notices") {
				t.Errorf("%s names the notices of a project without a go.mod:\n%s", name, got)
			}
		}
	})
}
