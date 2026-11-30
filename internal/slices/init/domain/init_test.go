package domain

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestInitializeSelectsStacks(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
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
	checkInitConfigurationFailure(t, bin, project, "mise.toml already exists")
	data, err := os.ReadFile(filepath.Join(project, "mise.toml"))
	if err != nil || string(data) != existing {
		t.Fatalf("init changed mise.toml: %q, %v", data, err)
	}
}

func TestInitializeRejectsInvalidLockSidecar(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	t.Setenv(lockResolverFixture, "invalid-sidecar")
	project := t.TempDir()
	writeInitFile(t, project, "index.ts", nil, 0o600)
	checkInitConfigurationFailure(t, bin, project, "invalid mise sidecar for npm:oxlint")
	if _, err := os.Stat(filepath.Join(project, "mise.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected no mise.toml after lock failure, stat returned %v", err)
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
		args = append(args, "-cover")
		if mode := testing.CoverMode(); mode != "" {
			args = append(args, "-covermode="+mode)
		}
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
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "init", "--json")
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

const lockResolverFixture = "ANTI_SLOP_TEST_LOCK_RESOLVER"

func installLockResolver(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	writeInitFile(t, dir, "mise.exe", data, 0o700)
	writeInitFile(t, dir, "mise", data, 0o700)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(lockResolverFixture, "1")
}

func TestMain(m *testing.M) {
	if os.Getenv(lockResolverFixture) != "" {
		if err := respondToLockCommand(os.Args[1:]); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func respondToLockCommand(args []string) error {
	if len(args) == 1 && args[0] == "lock" {
		if os.Getenv("AUBE_MINIMUM_RELEASE_AGE_STRICT") != "true" {
			return errors.New("expected strict minimum npm release age")
		}
		return os.WriteFile("mise.lock", []byte("lockfile_version = 3\n"), 0o600)
	}
	if len(args) != 3 || args[0] != "lock" || args[1] != "--sidecars" || args[2] != "--json" {
		return fmt.Errorf("unexpected lock command %q", args)
	}
	return reportLockSidecars()
}

func reportLockSidecars() error {
	type sidecar struct{ Tool, Version, Graph, Path, Digest string }
	report := struct {
		Lockfile string
		Sidecars []sidecar
	}{Lockfile: "mise.lock"}
	const version = "1.2.3"
	for _, name := range []string{"oxlint", "@interfere/landmines"} {
		parent := "npm-oxlint"
		if name == "@interfere/landmines" {
			parent = "npm-interfere-landmines"
		}
		dir := ".mise/locks/" + parent + "/" + version
		if name == "oxlint" && os.Getenv(lockResolverFixture) == "invalid-sidecar" {
			dir += "-other"
		}
		integrity := base64.StdEncoding.EncodeToString(make([]byte, 64))
		lock := fmt.Appendf(nil, "packages:\n  %q:\n    resolution:\n      integrity: sha512-%s\n", name+"@"+version, integrity)
		if err := os.MkdirAll(filepath.FromSlash(dir), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "aube-lock.yaml"), lock, 0o600); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}\n"), 0o600); err != nil {
			return err
		}
		report.Sidecars = append(report.Sidecars, sidecar{
			Tool: "npm:" + name, Version: version, Graph: "aube", Path: dir,
			Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(lock)),
		})
	}
	return json.NewEncoder(os.Stdout).Encode([]any{report})
}
