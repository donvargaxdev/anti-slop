package features

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	// secretsVersion is the gitleaks init pins; tools/bin/pinned runs the same release.
	secretsVersion = "8.30.1"
	secretsKey     = `"github:gitleaks/gitleaks"`
	secretsTask    = "[tasks.secrets]"
	secretsConfig  = ".gitleaks.toml"
	// ownedRule is the rule of the project's own gitleaks configuration, which extends
	// the default rules and adds one for a made-up key format.
	ownedRule = "acme-internal-key"
	ownedFile = `# The project's own configuration, kept as it is.
title = "acme"

[extend]
useDefault = true

[[rules]]
id = "` + ownedRule + `"
description = "An internal key"
regex = '''ACME-[0-9]{12}'''
keywords = ["acme-"]
`
)

// secretsAlphabet builds the fake tokens: letters and digits, in an order no pattern
// of a real token follows.
const secretsAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// fakeToken is a GitHub personal access token's shape, with a suffix of 36 characters. It
// is made when the test runs, so no file of this repository holds it.
func fakeToken() string {
	var suffix strings.Builder
	for i := range 36 {
		suffix.WriteByte(secretsAlphabet[(i*7+3)%len(secretsAlphabet)])
	}
	return "gh" + "p_" + suffix.String()
}

// fakeOwnedKey is a key of the format the project's own rule names.
func fakeOwnedKey() string {
	return "ACME" + "-" + strconv.Itoa(482915037264)
}

// gitleaksDir is the folder of the pinned gitleaks to put on the PATH. The launcher of
// this repository fetches the release and checks it against the checksum it pins, the one
// init writes to mise.lock; failing that, a gitleaks the PATH already has is used.
func gitleaksDir(ctx context.Context) (string, error) {
	root, err := moduleRoot()
	if err != nil {
		return "", err
	}
	launcher := filepath.Join(root, "tools", "bin", "pinned")
	// The launcher prints a path in the shell's own form. Under Git for Windows that is a
	// POSIX one (/d/a/…), which Go cannot split or put on a Windows PATH, so cygpath, where
	// the shell has it, turns it into the native form.
	const nativePath = `p=$(sh "$1" --path gitleaks) || exit; if command -v cygpath >/dev/null 2>&1; then cygpath -w "$p"; else printf '%s\n' "$p"; fi`
	out, launchErr := exec.CommandContext(ctx, "sh", "-c", nativePath, "sh", launcher).Output()
	if launchErr == nil {
		return filepath.Dir(strings.TrimSpace(string(out))), nil
	}
	if found, err := exec.LookPath("gitleaks"); err == nil {
		return filepath.Dir(found), nil
	}
	return "", launchErr
}

// miseShim is a folder holding a mise that runs what follows `exec --`, which is all the
// generated hook asks of it: the real mise puts the pinned tool on the PATH, and here
// gitleaksDir does.
func miseShim(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = exec ] && [ \"$2\" = -- ] || { echo \"mise shim: unsupported: $*\" >&2; exit 64; }\nshift 2\nexec \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "mise"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// miseTask is the command of a task in mise.toml, which the generated file writes as a
// one-line basic string.
func miseTask(t *testing.T, project, header string) string {
	t.Helper()
	_, table, found := strings.Cut(readProjectFile(t, project, "mise.toml"), header+"\n")
	if !found {
		t.Fatalf("mise.toml has no %s", header)
	}
	for line := range strings.Lines(table) {
		if strings.HasPrefix(line, "[") {
			break
		}
		if value, ok := strings.CutPrefix(line, "run = "); ok {
			command, err := strconv.Unquote(strings.TrimSpace(value))
			if err != nil {
				t.Fatalf("the run line of %s is not a quoted string: %v", header, err)
			}
			return command
		}
	}
	t.Fatalf("%s has no run line", header)
	return ""
}

// runMiseTask runs the command of a mise task in the project the way mise does: by the shell,
// in the project's root. It returns what the task printed and whether it succeeded.
func runMiseTask(t *testing.T, project, command string) (string, bool) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "-c", command)
	cmd.Dir = project
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func TestInitSecretScan(t *testing.T) {
	useSecretScanTools(t)
	bin := rolesBinary(t)
	for _, fixture := range []struct {
		name  string
		files map[string]string
	}{
		{"a Go module", map[string]string{"go.mod": hooksMod, "main.go": hooksMain, "README.md": "# App\n"}},
		{"a repository of documents with no go.mod", map[string]string{"README.md": "# Docs\n\nProse only.\n"}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			for _, tc := range []struct {
				name string
				run  func(*testing.T, string, map[string]string)
			}{
				{"init pins gitleaks and writes the task and the hook", secretsWritten},
				{"a repository without the token passes the hook and the task", secretsClean},
				{"a staged token fails the hook and a committed one fails the task", secretsLeak},
				{"a second init keeps the project's own gitleaks configuration", secretsKeepConfig},
			} {
				t.Run(tc.name, func(t *testing.T) { tc.run(t, bin, fixture.files) })
			}
		})
	}
}

func secretsWritten(t *testing.T, bin string, files map[string]string) {
	project := hookProject(t, bin, files)
	manifest := readProjectFile(t, project, "mise.toml")
	requireAll(t, "mise.toml", manifest, secretsKey+` = "`+secretsVersion+`"`, secretsTask,
		"gitleaks git --redact --verbose")
	lock := readProjectFile(t, project, "mise.lock")
	requireAll(t, "mise.lock", lock, `[[tools."github:gitleaks/gitleaks"]]`, `version = "`+secretsVersion+`"`,
		"gitleaks_"+secretsVersion+"_linux_x64.tar.gz", "sha256:551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb",
		"gitleaks_"+secretsVersion+"_darwin_arm64.tar.gz", "gitleaks_"+secretsVersion+"_windows_x64.zip")
	hooks := readProjectFile(t, project, hooksFile)
	requireAll(t, hooksFile, hooks, "gitleaks git --staged --redact")
	if got := strings.Count(hooks, "gitleaks"); got != 1 {
		t.Errorf("%s names gitleaks %d times after two inits, want once:\n%s", hooksFile, got, hooks)
	}
	if got := strings.Count(manifest, secretsTask); got != 1 {
		t.Errorf("mise.toml holds the secrets task %d times, want once", got)
	}
	requireNoFile(t, project, secretsConfig)
	for _, script := range []string{".anti-slop/gitleaks.sh", ".anti-slop/secrets.sh", ".anti-slop/hooks.sh"} {
		requireNoFile(t, project, script)
	}
}

func secretsClean(t *testing.T, bin string, files map[string]string) {
	project := hookProject(t, bin, files)
	task := miseTask(t, project, secretsTask)
	if out, ok := runMiseTask(t, project, task); !ok {
		t.Fatalf("the task failed on the repository as it was committed:\n%s", out)
	}
	gitIn(t, project, "add", "--all")
	if out, ok := gitOutcome(t, project, "commit", "-q", "-m", "adopt"); !ok {
		t.Fatalf("the hook refused the generated files:\n%s", out)
	}
	writeProjectFile(t, project, "NOTES.md", "More prose, with no credential in it.\n")
	gitIn(t, project, "add", "NOTES.md")
	if out, ok := gitOutcome(t, project, "commit", "-q", "-m", "notes"); !ok {
		t.Fatalf("the hook refused a change with no token:\n%s", out)
	}
	if out, ok := runMiseTask(t, project, task); !ok {
		t.Fatalf("the task failed on a repository with no token:\n%s", out)
	}
}

func secretsLeak(t *testing.T, bin string, files map[string]string) {
	project := hookProject(t, bin, files)
	token := fakeToken()
	task := miseTask(t, project, secretsTask)
	writeProjectFile(t, project, "settings.env", "API_TOKEN="+token+"\n")
	gitIn(t, project, "add", "settings.env")
	out, ok := gitOutcome(t, project, "commit", "-q", "-m", "leak")
	requireRefusal(t, "the commit", out, ok, token)
	if head := strings.TrimSpace(gitIn(t, project, "log", "--format=%s")); strings.Contains(head, "leak") {
		t.Errorf("the refused commit was recorded:\n%s", head)
	}
	// The hook is a guard a person can skip, so the task is the check that stays.
	gitIn(t, project, "commit", "-q", "--no-verify", "-m", "leak")
	out, ok = runMiseTask(t, project, task)
	requireRefusal(t, "the task", out, ok, token)
	gitIn(t, project, "rm", "-q", "settings.env")
	gitIn(t, project, "commit", "-q", "--no-verify", "-m", "remove it")
	if out, ok := runMiseTask(t, project, task); ok {
		t.Errorf("the task passed with the token still in the history:\n%s", out)
	}
}

// requireRefusal checks that a guard failed, named the rule and did not print the token.
func requireRefusal(t *testing.T, what, out string, ok bool, token string) {
	t.Helper()
	if ok {
		t.Errorf("%s succeeded with a token in it:\n%s", what, out)
	}
	requireAll(t, what+" output", out, "github-pat", "settings.env")
	if strings.Contains(out, token) || strings.Contains(out, token[4:]) {
		t.Errorf("%s printed the token:\n%s", what, out)
	}
}

func secretsKeepConfig(t *testing.T, bin string, files map[string]string) {
	project, _ := layerFixture(t, withFile(files, secretsConfig, ownedFile))
	gitIn(t, project, "switch", "-q", "main")
	for range 2 {
		if run := runInit(t, bin, project); run.code != 0 {
			t.Fatalf("init exited %d:\n%s%s", run.code, run.stdout, run.stderr)
		}
	}
	if got := readProjectFile(t, project, secretsConfig); got != ownedFile {
		t.Errorf("init changed the gitleaks configuration to\n%s", got)
	}
	key := fakeOwnedKey()
	writeProjectFile(t, project, "keys.env", "KEY="+key+"\n")
	gitIn(t, project, "add", "keys.env")
	out, ok := gitOutcome(t, project, "commit", "-q", "-m", "key")
	if ok {
		t.Errorf("the commit of a key the project's own rule names succeeded:\n%s", out)
	}
	requireAll(t, "the hook output", out, ownedRule)
	if strings.Contains(out, key) {
		t.Errorf("the hook printed the key:\n%s", out)
	}
	// The default rules still apply beside the project's own.
	gitIn(t, project, "rm", "-q", "--cached", "keys.env")
	writeProjectFile(t, project, "settings.env", "API_TOKEN="+fakeToken()+"\n")
	gitIn(t, project, "add", "settings.env")
	if out, ok := gitOutcome(t, project, "commit", "-q", "-m", "token"); ok || !strings.Contains(out, "github-pat") {
		t.Errorf("the default rules were lost: %v\n%s", ok, out)
	}
}

// withFile is files and one more.
func withFile(files map[string]string, name, content string) map[string]string {
	out := map[string]string{name: content}
	for k, v := range files {
		out[k] = v
	}
	return out
}

var pinnedGitleaks struct {
	once sync.Once
	dir  string
	err  error
}

// useSecretScanTools puts the pinned gitleaks, and a mise that runs what follows `exec --`,
// first on the PATH for the test. Init's pre-commit hook scans every commit with gitleaks, so
// each test that commits in a project init has configured needs them.
func useSecretScanTools(t *testing.T) {
	t.Helper()
	pinnedGitleaks.once.Do(func() {
		pinnedGitleaks.dir, pinnedGitleaks.err = gitleaksDir(t.Context())
	})
	if pinnedGitleaks.err != nil {
		t.Skipf("gitleaks %s is not on the PATH and cannot be fetched: %v", secretsVersion, pinnedGitleaks.err)
	}
	t.Setenv("PATH", strings.Join([]string{miseShim(t), pinnedGitleaks.dir, os.Getenv("PATH")}, string(os.PathListSeparator)))
}
