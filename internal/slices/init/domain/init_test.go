package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestInitializeSelectsStacks(t *testing.T) {
	bin := initBinary(t)
	cases := []struct {
		name    string
		sources []string
		configs []string
	}{
		{"Go", []string{"Makefile", "src/only_test.go"}, []string{".golangci.yml"}},
		{"TypeScript", []string{"pkg/VIEW.TSX"}, []string{"oxlintrc.json"}},
		{"prose", []string{"docs/Guide.markdown"}, []string{".vale.ini"}},
		{"mixed", []string{"src/only_test.go", "pkg/VIEW.TSX", "docs/Guide.markdown"},
			[]string{".golangci.yml", "oxlintrc.json", ".vale.ini"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			for _, name := range tc.sources {
				writeInitFile(t, project, name, nil, 0o600)
			}
			code, stdout, stderr := invokeInit(t, bin, project)
			if code != 0 {
				t.Fatalf("init exited %d, want 0; stdout %s, stderr %s", code, stdout, stderr)
			}
			var response struct {
				Schema int
				OK     bool
			}
			if err := json.Unmarshal([]byte(stdout), &response); err != nil {
				t.Fatalf("read init response: %v", err)
			}
			if response.Schema != 1 || !response.OK || stderr != "" {
				t.Fatalf("expected schema 1 and ok with empty stderr, got stdout %s, stderr %s", stdout, stderr)
			}
			for _, config := range []string{".golangci.yml", "oxlintrc.json", ".vale.ini"} {
				data, err := os.ReadFile(filepath.Join(project, config))
				if slices.Contains(tc.configs, config) {
					if len(data) == 0 || err != nil {
						t.Errorf("expected a nonempty %s: %v", config, err)
					}
				} else if !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("expected no %s: %v", config, err)
				}
			}
		})
	}
}

func TestInitializeRejectsBlockedDirectory(t *testing.T) {
	bin := initBinary(t)
	project := t.TempDir()
	writeInitFile(t, project, "fixture.go", nil, 0o600)
	writeInitFile(t, project, ".anti-slop/go", []byte("owned by the project\n"), 0o600)
	checkInitConfigurationFailure(t, bin, project, ".anti-slop/go must be a project directory")
	entries, err := os.ReadDir(filepath.Join(project, ".anti-slop"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "go" {
		t.Errorf("init left partial configuration: %v", entries)
	}
}

func TestInitializeMergesIntoOwnedMiseConfiguration(t *testing.T) {
	bin := initBinary(t)
	project := t.TempDir()
	const existing = "[env]\nPROJECT_NAME = \"fixture\"\n"
	writeInitFile(t, project, "fixture.go", nil, 0o600)
	writeInitFile(t, project, "mise.toml", []byte(existing), 0o600)
	code, stdout, stderr := invokeInitWithFlag(t, bin, project, "--no-json")
	if code != 0 {
		t.Fatalf("expected init to exit 0, got %d; stdout %s, stderr %s", code, stdout, stderr)
	}
	data, err := os.ReadFile(filepath.Join(project, "mise.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{existing, "# anti-slop init: managed by init", "[tasks.lint]"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("mise.toml lacks %q:\n%s", want, data)
		}
	}
}

func TestProjectPortContract(t *testing.T) {
	bin := initBinary(t)
	project := t.TempDir()
	writeInitFile(t, project, "fixture.go", nil, 0o600)
	code, stdout, stderr := invokeInit(t, bin, project)
	if code != 0 {
		t.Fatalf("init exited %d, want 0; stdout %s, stderr %s", code, stdout, stderr)
	}
	args := []string{"test", "-count=1"}
	if initCoverageDir() != "" {
		args = append(args, "-covermode="+initCoverageMode(), "-coverpkg=./internal/slices/init/...")
	}
	args = append(args, "./internal/slices/init/domain/testdata/projectcontract")
	if dir := initCoverageDir(); dir != "" {
		args = append(args, "-args", "-test.gocoverdir="+dir)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = filepath.Join("..", "..", "..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Project port contract: %v\n%s", err, out)
	}
}

func TestInitializeKeepsExistingConfiguration(t *testing.T) {
	bin := initBinary(t)
	project := t.TempDir()
	writeInitFile(t, project, "fixture.go", nil, 0o600)
	for range 2 {
		code, stdout, stderr := invokeInit(t, bin, project)
		if code != 0 {
			t.Fatalf("init exited %d, want 0; stdout %s, stderr %s", code, stdout, stderr)
		}
	}
	const existing = "custom configuration\n"
	writeInitFile(t, project, "mise.toml", []byte(existing), 0o600)
	checkInitConfigurationFailure(t, bin, project, "mise.toml cannot be parsed as TOML")
	data, err := os.ReadFile(filepath.Join(project, "mise.toml"))
	if err != nil || string(data) != existing {
		t.Fatalf("init changed mise.toml: %q, %v", data, err)
	}
}

func checkInitConfigurationFailure(t *testing.T, bin, project, message string) {
	t.Helper()
	code, stdout, stderr := invokeInit(t, bin, project)
	if code != 82 || stderr != "" {
		t.Fatalf("init exited %d, want 82 with empty stderr; stdout %s, stderr %s", code, stdout, stderr)
	}
	var result struct {
		Problems []struct{ Rule, Message string }
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("read init response: %v", err)
	}
	if len(result.Problems) != 1 || result.Problems[0].Rule != "init.configuration" ||
		!strings.Contains(result.Problems[0].Message, message) {
		t.Fatalf("expected init.configuration mentioning %q, got %s", message, stdout)
	}
}

func TestInitializeRefusesUnsupportedFiles(t *testing.T) {
	bin := initBinary(t)
	project := t.TempDir()
	writeInitFile(t, project, "Makefile", nil, 0o600)
	writeInitFile(t, project, "main.js", nil, 0o600)
	code, stdout, stderr := invokeInit(t, bin, project)
	if code != 82 || stderr != "" {
		t.Fatalf("init exited %d, want 82 with empty stderr; stdout %s, stderr %s", code, stdout, stderr)
	}
	var result struct {
		Problems []struct{ Rule string }
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("read init response: %v", err)
	}
	if len(result.Problems) != 1 || result.Problems[0].Rule != "init.unsupported" {
		t.Errorf("expected init.unsupported, got %s", stdout)
	}
	entries, err := os.ReadDir(project)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("expected only the two source files, found %v", entries)
	}
}

func initBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "anti-slop.exe")
	args := []string{"build", "-buildvcs=false", "-o", bin}
	if initCoverageDir() != "" {
		args = append(args, "-cover", "-covermode="+initCoverageMode())
	}
	args = append(args, "./cmd/anti-slop")
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = filepath.Join("..", "..", "..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build anti-slop: %v\n%s", err, out)
	}
	return bin
}

func invokeInit(t *testing.T, bin, project string) (int, string, string) {
	t.Helper()
	return invokeInitWithFlag(t, bin, project, "--json")
}

func invokeInitWithFlag(t *testing.T, bin, project, flag string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "init", flag)
	cmd.Dir = project
	if dir := initCoverageDir(); dir != "" {
		cmd.Env = append(cmd.Environ(), "GOCOVERDIR="+dir)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run init: %v", err)
		}
		code = exit.ExitCode()
	}
	return code, stdout.String(), stderr.String()
}

func initCoverageDir() string {
	if dir := os.Getenv("ANTI_SLOP_TEST_COVER_DIR"); dir != "" {
		return dir
	}
	return os.Getenv("GOCOVERDIR")
}

func initCoverageMode() string {
	if mode := testing.CoverMode(); mode != "" {
		return mode
	}
	return "atomic"
}

func writeInitFile(t *testing.T, dir, name string, data []byte, mode fs.FileMode) {
	t.Helper()
	target := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, mode); err != nil {
		t.Fatal(err)
	}
}

func TestInitializePinsNodeOnlyWhenTheProjectPinsNone(t *testing.T) {
	bin := initBinary(t)
	nodeLine := regexp.MustCompile(`(?m)^node *=`)
	initialized := func(t *testing.T, files map[string]string) string {
		t.Helper()
		project := t.TempDir()
		writeInitFile(t, project, "index.ts", nil, 0o600)
		for name, contents := range files {
			writeInitFile(t, project, name, []byte(contents), 0o600)
		}
		if code, stdout, stderr := invokeInit(t, bin, project); code != 0 {
			t.Fatalf("init exited %d; stdout %s, stderr %s", code, stdout, stderr)
		}
		return project
	}
	read := func(t *testing.T, project, name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(project, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	t.Run("no pin of the project's", func(t *testing.T) {
		got := read(t, initialized(t, nil), "mise.toml")
		if !strings.Contains(got, "# anti-slop init:") || len(nodeLine.FindAllString(got, -1)) != 1 {
			t.Errorf("init pinned node %d times, want once, marked:\n%s", len(nodeLine.FindAllString(got, -1)), got)
		}
	})
	t.Run(".node-version", func(t *testing.T) {
		got := read(t, initialized(t, map[string]string{".node-version": "24\n"}), "mise.toml")
		if nodeLine.MatchString(got) {
			t.Errorf("init pinned node beside .node-version:\n%s", got)
		}
	})
	t.Run("a pin in mise.toml", func(t *testing.T) {
		got := read(t, initialized(t, map[string]string{"mise.toml": "[tools]\nnode = \"24.1.0\"\n"}), "mise.toml")
		if len(nodeLine.FindAllString(got, -1)) != 1 || !strings.Contains(got, `node = "24.1.0"`) {
			t.Errorf("init did not leave the project's one node pin:\n%s", got)
		}
	})
	t.Run("a pin made after init's", func(t *testing.T) {
		project := initialized(t, nil)
		writeInitFile(t, project, ".node-version", []byte("24\n"), 0o600)
		if code, stdout, stderr := invokeInit(t, bin, project); code != 0 {
			t.Fatalf("init exited %d; stdout %s, stderr %s", code, stdout, stderr)
		}
		if got := read(t, project, "mise.toml"); nodeLine.MatchString(got) {
			t.Errorf("init kept its node pin beside .node-version:\n%s", got)
		}
	})
	t.Run("a tool the project pins itself", func(t *testing.T) {
		own := "[tools]\n\"npm:oxlint\" = \"1.92.0\"\n"
		project := initialized(t, map[string]string{"mise.toml": own})
		if got := read(t, project, "mise.toml"); strings.Count(got, `"npm:oxlint" =`) != 1 || !strings.Contains(got, own) {
			t.Errorf("init changed the project's oxlint pin:\n%s", got)
		}
		if got := read(t, project, "mise.lock"); strings.Contains(got, `"npm:oxlint"`) {
			t.Errorf("init wrote a lock entry for the project's oxlint:\n%s", got)
		}
		if _, err := os.Stat(filepath.Join(project, ".mise", "locks", "npm-oxlint")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("init wrote a sidecar for the project's oxlint: %v", err)
		}
	})
}
