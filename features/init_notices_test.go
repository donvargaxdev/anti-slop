package features

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

const (
	noticeModule = "example.invalid/noticeapp"
	// noticeDependency is the licensed module the notices must name.
	noticeDependency = "example.invalid/licensed"
	noticeCopyright  = "Copyright (c) 2026 Licensed Fixture Authors"
	// noticeVersion and noticeSum are what init pins: the module of go-licenses and the
	// checksum go.sum holds for it.
	noticeTool    = "github.com/google/go-licenses/v2"
	noticeVersion = "2.0.1"
	noticeSum     = "h1:ti+9bi5o7DKbeeg5eBb/uZTgsaPNoJaLCh93cRcXsW8="
	// noticeHandWritten is attribution a person wrote before init ran.
	noticeHandWritten = "Portions of this project are Copyright (c) 2020 Hand Written Attribution."
)

const noticeLicense = "MIT License\n\n" + noticeCopyright + "\n\n" +
	"Permission is hereby granted, free of charge, to any person obtaining a copy\n" +
	"of this software and associated documentation files (the \"Software\"), to deal\n" +
	"in the Software without restriction, including without limitation the rights\n" +
	"to use, copy, modify, merge, publish, distribute, sublicense, and/or sell\n" +
	"copies of the Software, and to permit persons to whom the Software is\n" +
	"furnished to do so, subject to the following conditions:\n\n" +
	"The above copyright notice and this permission notice shall be included in all\n" +
	"copies or substantial portions of the Software.\n\n" +
	"THE SOFTWARE IS PROVIDED \"AS IS\", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR\n" +
	"IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,\n" +
	"FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE\n" +
	"AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER\n" +
	"LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,\n" +
	"OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE\n" +
	"SOFTWARE.\n"

const noticeMain = "package main\n\nimport \"" + noticeDependency + "\"\n\nfunc main() { _ = licensed.Name() }\n"

// standIn is the part of go-licenses that init's script uses, for a machine that has not
// the pinned tool and cannot fetch it: save copies the licence and notice files of each
// module the packages build, but the module named by --ignore, to a folder of its own.
// Finding a licence, which is the pinned tool's work, is all it does of that.
const standIn = `package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	var ignore, dest string
	var packages []string
	args := os.Args[2:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--ignore":
			i++
			ignore = args[i]
		case "--save_path":
			i++
			dest = args[i]
		case "--force":
			os.RemoveAll(dest)
		default:
			packages = append(packages, args[i])
		}
	}
	list := append([]string{"list", "-deps", "-f", "{{with .Module}}{{.Path}} {{.Dir}}{{end}}"}, packages...)
	out, err := exec.Command("go", list...).Output()
	if err != nil {
		os.Exit(1)
	}
	for _, line := range strings.Split(string(out), "\n") {
		module, dir, found := strings.Cut(line, " ")
		if !found || module == ignore {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "COPYLEFT")); err == nil {
			// A licence that requires it: the whole source of the module is saved.
			filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				rel, _ := filepath.Rel(dir, path)
				data, err := os.ReadFile(path)
				if err == nil {
					target := filepath.Join(dest, module, rel)
					os.MkdirAll(filepath.Dir(target), 0o755)
					err = os.WriteFile(target, data, 0o644)
				}
				return err
			})
			continue
		}
		for _, name := range []string{"LICENSE", "NOTICE"} {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			target := filepath.Join(dest, module, name)
			os.MkdirAll(filepath.Dir(target), 0o755)
			os.WriteFile(target, data, 0o644)
		}
	}
}
`

var builtNoticeTool struct {
	once sync.Once
	root string
	bin  string
	sum  string
	err  error
}

// noticeProxy is a module proxy as a folder of files. It serves the licensed dependency
// and the stand-in's module, each at the version init pins or at v1.0.0.
func noticeProxy(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proxy")
	writeNoticeModule(t, dir, noticeDependency, "v1.0.0", map[string]string{
		"go.mod":  "module " + noticeDependency + "\n\ngo 1.27\n",
		"LICENSE": noticeLicense,
		"l.go":    "package licensed\n\nfunc Name() string { return \"licensed\" }\n",
	})
	return dir
}

// writeNoticeModule writes one release of a module into the proxy folder: the files of
// the zip and the .mod, .info and list files the go command reads.
func writeNoticeModule(t *testing.T, proxy, module, version string, files map[string]string) {
	t.Helper()
	var archive bytes.Buffer
	zipped := zip.NewWriter(&archive)
	for name, content := range files {
		w, err := zipped.Create(module + "@" + version + "/" + name)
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
	versions := filepath.Join(proxy, filepath.FromSlash(module), "@v")
	writeProjectFile(t, versions, version+".mod", files["go.mod"])
	writeProjectFile(t, versions, version+".info", `{"Version":"`+version+`","Time":"2026-01-01T00:00:00Z"}`)
	writeProjectFile(t, versions, version+".zip", archive.String())
	writeProjectFile(t, versions, "list", version+"\n")
}

// noticeTools is the folder of a go-licenses to put on the PATH, and the checksum its build
// information names for the module. It is the pinned tool when the PATH has it, which mise
// install --locked puts there, and else the stand-in, built from a module proxy of files
// as the pinned version, which names a checksum of its own.
func noticeTools(t *testing.T) (string, string) {
	t.Helper()
	if found, err := exec.LookPath("go-licenses"); err == nil {
		if sum := noticeBuildSum(t.Context(), found); sum == noticeSum {
			return filepath.Dir(found), sum
		}
	}
	builtNoticeTool.once.Do(func() {
		builtNoticeTool.root, builtNoticeTool.bin, builtNoticeTool.sum, builtNoticeTool.err = buildStandIn(t.Context())
	})
	if builtNoticeTool.err != nil {
		t.Fatalf("the stand-in for go-licenses did not build: %v", builtNoticeTool.err)
	}
	return builtNoticeTool.bin, builtNoticeTool.sum
}

// noticeBuildSum is the checksum the binary's build information gives the go-licenses module.
func noticeBuildSum(ctx context.Context, binary string) string {
	cmd := exec.CommandContext(ctx, "go", "version", "-m", binary)
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) == 4 && (fields[0] == "mod" || fields[0] == "dep") && fields[1] == noticeTool && fields[2] == "v"+noticeVersion {
			return fields[3]
		}
	}
	return ""
}

func buildStandIn(ctx context.Context) (string, string, string, error) {
	root, err := os.MkdirTemp("", "anti-slop-go-licenses-")
	if err != nil {
		return "", "", "", err
	}
	proxy := filepath.Join(root, "proxy")
	if err := writeStandInModule(proxy); err != nil {
		return root, "", "", err
	}
	bin := filepath.Join(root, "bin")
	cmd := exec.CommandContext(ctx, "go", "install", noticeTool+"@v"+noticeVersion)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOBIN="+bin, "GOPROXY="+fileURL(proxy), "GOSUMDB=off", "GOFLAGS=-modcacherw",
		"GOMODCACHE="+filepath.Join(root, "modcache"), "GOWORK=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		return root, "", "", fmt.Errorf("%w\n%s", err, out)
	}
	binary := filepath.Join(bin, "go-licenses")
	sum := noticeBuildSum(ctx, binary)
	if sum == "" {
		return root, "", "", fmt.Errorf("%s names no checksum for %s", binary, noticeTool)
	}
	return root, bin, sum, nil
}

// writeStandInModule puts the stand-in's module into a proxy folder, as v2.0.1.
func writeStandInModule(proxy string) error {
	module := noticeTool
	version := "v" + noticeVersion
	files := map[string]string{"go.mod": "module " + module + "\n\ngo 1.27\n", "main.go": standIn}
	var archive bytes.Buffer
	zipped := zip.NewWriter(&archive)
	for name, content := range files {
		w, err := zipped.Create(module + "@" + version + "/" + name)
		if err == nil {
			_, err = w.Write([]byte(content))
		}
		if err != nil {
			return err
		}
	}
	if err := zipped.Close(); err != nil {
		return err
	}
	versions := filepath.Join(proxy, filepath.FromSlash(module), "@v")
	if err := os.MkdirAll(versions, 0o750); err != nil {
		return err
	}
	for name, content := range map[string][]byte{
		version + ".mod":  []byte(files["go.mod"]),
		version + ".info": []byte(`{"Version":"` + version + `","Time":"2026-01-01T00:00:00Z"}`),
		version + ".zip":  archive.Bytes(),
		"list":            []byte(version + "\n"),
	} {
		if err := os.WriteFile(filepath.Join(versions, name), content, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// noticeWorld is what the generated command reads besides the project: the module proxy and
// the tool, and the environment that points the go command at them.
type noticeWorld struct {
	env []string
	// sum is the checksum the tool's build information names.
	sum string
}

func newNoticeWorld(t *testing.T) noticeWorld {
	t.Helper()
	return newNoticeWorldWith(t, nil)
}

// newNoticeWorldWith is the world with more modules in the proxy, each by its module path
// and the files of its v1.0.0.
func newNoticeWorldWith(t *testing.T, modules map[string]map[string]string) noticeWorld {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("the generated command is a POSIX shell script")
	}
	bin, sum := noticeTools(t)
	root := t.TempDir()
	proxy := noticeProxy(t)
	for module, files := range modules {
		writeNoticeModule(t, proxy, module, "v1.0.0", files)
	}
	return noticeWorld{sum: sum, env: []string{
		"GOPROXY=" + fileURL(proxy),
		"GOSUMDB=off",
		"GOFLAGS=-modcacherw",
		"GOMODCACHE=" + filepath.Join(root, "modcache"),
		"GOWORK=off",
		"GOTOOLCHAIN=local",
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
	}}
}

// project is a Go module that builds the licensed dependency.
func (w noticeWorld) project(t *testing.T, extra map[string]string) string {
	t.Helper()
	project := t.TempDir()
	files := map[string]string{
		"go.mod":  "module " + noticeModule + "\n\ngo 1.27\n\nrequire " + noticeDependency + " v1.0.0\n",
		"main.go": noticeMain,
		"LICENSE": "The project's own licence, which is not a dependency's.\n",
	}
	for name, content := range extra {
		files[name] = content
	}
	for name, content := range files {
		writeProjectFile(t, project, name, content)
	}
	cmd := exec.CommandContext(t.Context(), "go", "mod", "tidy")
	cmd.Dir = project
	cmd.Env = append(os.Environ(), w.env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy: %v\n%s", err, out)
	}
	return project
}

type noticeRun struct {
	code           int
	stdout, stderr string
}

// notices runs the generated command as mise run notices does, with script as its file.
func (w noticeWorld) notices(t *testing.T, project, script string, extra ...string) noticeRun {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", script)
	cmd.Dir = project
	cmd.Env = append(append(os.Environ(), w.env...), extra...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run := noticeRun{}
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("the notices command did not run: %v", err)
		}
		run.code = exit.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
}

// scriptFor is the path of the generated command to run. It is the generated file itself
// when the tool is the pinned one. The stand-in names a checksum of its own, so a copy of
// the file takes that one in the pin's place, which is all the copy changes.
func (w noticeWorld) scriptFor(t *testing.T, project string) string {
	t.Helper()
	const generated = ".anti-slop/notices.sh"
	if w.sum == noticeSum {
		return generated
	}
	copied := ".anti-slop/notices-standin.sh"
	writeProjectFile(t, project, copied, strings.ReplaceAll(readProjectFile(t, project, generated), noticeSum, w.sum))
	return copied
}

func TestInitGoLicenceNotices(t *testing.T) {
	bin := rolesBinary(t)
	world := newNoticeWorld(t)
	t.Run("init pins the tool and wires the command", func(t *testing.T) {
		project := world.project(t, nil)
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || !result.Roles.Notices {
			t.Fatalf("init exited %d with roles %+v, want 0 and the licence notices", code, result.Roles)
		}
		requireAll(t, "mise.toml", readProjectFile(t, project, "mise.toml"),
			`"go:`+noticeTool+`" = "`+noticeVersion+`"`, noticeSum, "[tasks.notices]", "sh .anti-slop/notices.sh")
		requireAll(t, "mise.lock", readProjectFile(t, project, "mise.lock"),
			`[[tools."go:`+noticeTool+`"]]`, `version = "`+noticeVersion+`"`)
		requireAll(t, "the command", readProjectFile(t, project, ".anti-slop/notices.sh"),
			"go-licenses save", "v"+noticeVersion, noticeSum)
		if text := runInit(t, bin, project); text.code != 0 || !strings.Contains(text.stdout, "Licence notices: mise run notices") {
			t.Errorf("a second init exited %d and printed %q", text.code, text.stdout)
		}
	})
	t.Run("the notices name the dependency and keep its licence text and the attribution", func(t *testing.T) {
		project := world.project(t, map[string]string{"THIRD_PARTY_NOTICES.md": "# Notices\n\n" + noticeHandWritten + "\n"})
		initRoles(t, bin, project)
		script := world.scriptFor(t, project)
		first := world.notices(t, project, script)
		if first.code != 0 {
			t.Fatalf("the notices command exited %d:\n%s%s", first.code, first.stdout, first.stderr)
		}
		notices := readProjectFile(t, project, "THIRD_PARTY_NOTICES.md")
		requireAll(t, "THIRD_PARTY_NOTICES.md", notices, "# Notices\n\n"+noticeHandWritten+"\n", "## "+noticeDependency+"\n",
			noticeLicense)
		if strings.Contains(notices, "## "+noticeModule) || strings.Contains(notices, "own licence") {
			t.Errorf("the notices hold the project's own licence:\n%s", notices)
		}
		second := world.notices(t, project, script)
		if second.code != 0 || readProjectFile(t, project, "THIRD_PARTY_NOTICES.md") != notices {
			t.Errorf("a second run exited %d and gave other notices:\n%s", second.code, readProjectFile(t, project, "THIRD_PARTY_NOTICES.md"))
		}
		edited := strings.Replace(notices, noticeHandWritten, noticeHandWritten+" Added later.", 1)
		writeProjectFile(t, project, "THIRD_PARTY_NOTICES.md", edited)
		if third := world.notices(t, project, script); third.code != 0 || readProjectFile(t, project, "THIRD_PARTY_NOTICES.md") != edited {
			t.Errorf("a run over edited attribution exited %d and changed it:\n%s", third.code, readProjectFile(t, project, "THIRD_PARTY_NOTICES.md"))
		}
	})
	t.Run("a project with no notices file gets one", func(t *testing.T) {
		project := world.project(t, nil)
		initRoles(t, bin, project)
		if run := world.notices(t, project, world.scriptFor(t, project), "NOTICES_FILE=licences.md"); run.code != 0 {
			t.Fatalf("the notices command exited %d:\n%s%s", run.code, run.stdout, run.stderr)
		}
		requireAll(t, "licences.md", readProjectFile(t, project, "licences.md"), "<!-- anti-slop notices: begin.", noticeLicense,
			"<!-- anti-slop notices: end -->\n")
		requireNoFile(t, project, "THIRD_PARTY_NOTICES.md")
	})
	t.Run("a file with broken markers is not changed", func(t *testing.T) {
		const broken = "Attribution.\n<!-- anti-slop notices: end -->\n"
		project := world.project(t, map[string]string{"THIRD_PARTY_NOTICES.md": broken})
		initRoles(t, bin, project)
		run := world.notices(t, project, world.scriptFor(t, project))
		if run.code != 2 || readProjectFile(t, project, "THIRD_PARTY_NOTICES.md") != broken {
			t.Errorf("the command exited %d over broken markers:\n%s%s", run.code, run.stdout, run.stderr)
		}
	})
	t.Run("a tool that is not the pinned one is refused", func(t *testing.T) {
		project := world.project(t, nil)
		initRoles(t, bin, project)
		other := t.TempDir()
		writeProjectFile(t, other, "go-licenses", "#!/bin/sh\nexit 0\n")
		if err := os.Chmod(filepath.Join(other, "go-licenses"), 0o700); err != nil {
			t.Fatal(err)
		}
		run := world.notices(t, project, ".anti-slop/notices.sh", "PATH="+other+string(os.PathListSeparator)+os.Getenv("PATH"))
		requireAll(t, "the command's log", run.stderr, "is not github.com/google/go-licenses/v2 v"+noticeVersion)
		if run.code != 2 {
			t.Errorf("the command exited %d for another tool, want 2", run.code)
		}
		requireNoFile(t, project, "THIRD_PARTY_NOTICES.md")
	})
	t.Run("a project without a go.mod gets none of it", func(t *testing.T) {
		project := t.TempDir()
		writeProjectFile(t, project, "main.go", vulnBase)
		result, code := initRoles(t, bin, project)
		if code != 0 || result.Roles == nil || result.Roles.Notices {
			t.Fatalf("init exited %d with roles %+v, want 0 and no licence notices", code, result.Roles)
		}
		requireNoFile(t, project, ".anti-slop/notices.sh")
		for _, name := range []string{"mise.toml", "mise.lock"} {
			if got := readProjectFile(t, project, name); strings.Contains(got, "go-licenses") || strings.Contains(got, "notices") {
				t.Errorf("%s names the licence notices of a project without a go.mod:\n%s", name, got)
			}
		}
	})
}
