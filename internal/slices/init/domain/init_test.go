package domain

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
	installLockResolver(t)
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

func TestInitializeRejectsInvalidLockSidecar(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	for _, tc := range []struct{ mode, diagnostic string }{
		{"lock-failure", "mise lock could not resolve"},
		{"listing-failure", "mise lock --sidecars --json could not resolve"},
		{"invalid-listing", "read mise sidecar list"},
		{"missing-sidecar", "mise.lock has no aube sidecar for npm:oxlint"},
		{"invalid-sidecar", "invalid mise sidecar for npm:oxlint"},
		{"missing-graph", "aube-lock.yaml"},
		{"bad-digest", "mise.lock checksum does not match"},
		{"invalid-graph", "read .mise/locks/npm-oxlint/"},
		{"empty-graph", "has no resolved packages"},
		{"missing-integrity", "is missing SHA-512 integrity for oxlint@"},
		{"missing-manifest", "package.json"},
		{"missing-lock", "mise.lock"},
		{"ignores-npmrc", "does not resolve Oxlint to the pinned " + pinnedOxlint},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Setenv(lockResolverFixture, tc.mode)
			project := t.TempDir()
			writeInitFile(t, project, "index.ts", nil, 0o600)
			checkInitConfigurationFailure(t, bin, project, tc.diagnostic)
			entries, err := os.ReadDir(project)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Name() != "index.ts" {
				t.Fatalf("failed lock resolution left partial configuration: %v", entries)
			}
		})
	}
}

func TestTypeScriptLockFailureShowsTheToolError(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	t.Setenv(lockResolverFixture, "lock-failure-detail")
	project := t.TempDir()
	writeInitFile(t, project, "index.ts", nil, 0o600)
	_, stdout, _ := invokeInit(t, bin, project)
	var result struct{ Problems []struct{ Message string } }
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("read init response: %v", err)
	}
	if len(result.Problems) != 1 {
		t.Fatalf("expected one problem, got %s", stdout)
	}
	message := result.Problems[0].Message
	for _, want := range []string{"mise lock could not resolve", "exit status 1", "first line",
		"aube install failed: no version of @interfere/landmines matching 0.3.2", "second line"} {
		if !strings.Contains(message, want) {
			t.Errorf("message %q does not contain %q", message, want)
		}
	}
	for _, r := range message {
		if r < ' ' || r == 0x7f {
			t.Errorf("message %q keeps control character %q", message, r)
		}
	}
}

func TestInitializeRejectsInvalidPackageIntegrity(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	for _, mode := range []string{"integrity-without-prefix", "integrity-invalid-base64", "integrity-short-digest"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv(lockResolverFixture, mode)
			project := t.TempDir()
			writeInitFile(t, project, "index.ts", nil, 0o600)
			checkInitConfigurationFailure(t, bin, project, "is missing SHA-512 integrity for oxlint@")
			entries, err := os.ReadDir(project)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Name() != "index.ts" {
				t.Fatalf("invalid integrity left partial configuration: %v", entries)
			}
		})
	}
}

func TestInitializeReportsUnavailableLockWorkspace(t *testing.T) {
	bin := initBinary(t)
	project := t.TempDir()
	writeInitFile(t, project, "index.ts", nil, 0o600)
	absent := filepath.Join(project, "absent")
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, absent)
	}
	checkInitConfigurationFailure(t, bin, project, "absent")
	if _, err := os.Stat(filepath.Join(project, "mise.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected no configuration after lock workspace failure, stat returned %v", err)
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
	mode := os.Getenv(lockResolverFixture)
	if len(args) == 1 && args[0] == "lock" {
		if os.Getenv("AUBE_MINIMUM_RELEASE_AGE_STRICT") != "true" {
			return errors.New("expected strict minimum npm release age")
		}
		switch mode {
		case "lock-failure":
			return errors.New("lock resolution failed")
		case "lock-failure-detail":
			return errors.New("first line\n\x1b[31mERROR\x1b[0m aube install failed: no version of @interfere/landmines matching 0.3.2 is older than 10080 minute(s)\r\nsecond\x07 line")
		case "missing-lock":
			return nil
		}
		return os.WriteFile("mise.lock", []byte("lockfile_version = 3\n"), 0o600)
	}
	if len(args) != 3 || args[0] != "lock" || args[1] != "--sidecars" || args[2] != "--json" {
		return fmt.Errorf("unexpected lock command %q", args)
	}
	switch mode {
	case "listing-failure":
		return errors.New("could not list sidecars")
	case "invalid-listing":
		_, err := fmt.Fprint(os.Stdout, "{")
		return err
	}
	return reportLockSidecars(mode)
}

type lockSidecar struct{ Tool, Version, Graph, Path, Digest string }

type lockReport struct {
	Lockfile string
	Sidecars []lockSidecar
}

func reportLockSidecars(mode string) error {
	report := lockReport{Lockfile: "mise.lock"}
	for _, name := range []string{"oxlint", "@interfere/landmines"} {
		version := "1.2.3"
		parent := "npm-oxlint"
		sidecarMode := mode
		if name == "@interfere/landmines" {
			parent = "npm-interfere-landmines"
			sidecarMode = ""
			if mode == "ignores-npmrc" {
				sidecarMode = mode
			}
		}
		if mode == "pinned-sidecars" || mode == "pinned-mixed-lock" {
			version = map[string]string{"oxlint": "1.92.0", "@interfere/landmines": "0.3.2"}[name]
			sidecarMode = mode
		}
		if sidecarMode == "missing-sidecar" {
			continue
		}
		sidecar := lockSidecar{Tool: "npm:" + name, Version: version, Graph: "aube", Path: ".mise/locks/" + parent + "/" + version}
		if err := writeLockSidecar(&sidecar, name, sidecarMode); err != nil {
			return err
		}
		report.Sidecars = append(report.Sidecars, sidecar)
	}
	if mode == "pinned-mixed-lock" {
		if err := writeResolvedLock(report.Sidecars); err != nil {
			return err
		}
	}
	report.Sidecars = append(report.Sidecars, lockSidecar{Tool: "npm:other"})
	return json.NewEncoder(os.Stdout).Encode([]lockReport{{Lockfile: "other.lock"}, report})
}

func writeResolvedLock(sidecars []lockSidecar) error {
	var lock strings.Builder
	lock.WriteString("lockfile_version = 3\n")
	for _, sidecar := range sidecars {
		fmt.Fprintf(&lock, "\n[[tools.%q]]\nversion = %q\naube = { path = %q, digest = %q }\n",
			sidecar.Tool, sidecar.Version, sidecar.Path, sidecar.Digest)
	}
	return os.WriteFile("mise.lock", []byte(lock.String()), 0o600)
}

// pinnedOxlint is the Oxlint release init pins; newerOxlint is the release the fake registry
// published since, which the Landmines peer resolves to unless the user's npmrc overrides it.
const (
	pinnedOxlint = "1.92.0"
	newerOxlint  = "1.96.0"
)

// fixtureGraph is the graph mise resolves for a package. As against a real registry with a newer
// Oxlint, the Landmines peer is the newer release unless the user's npmrc, which the fake reads
// from NPM_CONFIG_USERCONFIG as mise does, overrides it. Overridden graphs record the override.
func fixtureGraph(sidecar lockSidecar, name, mode string) []byte {
	lock := fmt.Appendf(nil, "packages:\n  %q:\n    resolution:\n      integrity: %s\n", name+"@"+sidecar.Version, packageIntegrityFixture(mode))
	npmrc, _ := os.ReadFile(os.Getenv("NPM_CONFIG_USERCONFIG"))
	overridden := mode != "ignores-npmrc" && bytes.Contains(npmrc, []byte("overrides={\"oxlint\":\""+pinnedOxlint+"\"}"))
	if name == "@interfere/landmines" {
		peer := newerOxlint
		if overridden {
			peer = pinnedOxlint
		}
		lock = fmt.Appendf(lock, "snapshots:\n  '@interfere/landmines@%s(oxlint@%s)': {}\n", sidecar.Version, peer)
	}
	switch mode {
	case "pinned-mixed-lock":
		lock = append([]byte("lockfileVersion: '9.0'\n"), lock...)
	case "invalid-graph":
		return []byte("packages: [")
	case "empty-graph":
		return []byte("packages: {}\n")
	case "missing-integrity":
		return fmt.Appendf(nil, "packages:\n  %q: {}\n", name+"@"+sidecar.Version)
	}
	if overridden {
		lock = append([]byte("overrides:\n  oxlint: "+pinnedOxlint+"\n\n"), lock...)
	}
	return lock
}

// writeLockSidecar writes a sidecar once. A listing after that reports the graph as it is, as
// mise does when it accepts an edited graph.
func writeLockSidecar(sidecar *lockSidecar, name, mode string) error {
	if mode == "invalid-sidecar" {
		sidecar.Path += "-other"
	}
	graphPath := filepath.Join(sidecar.Path, "aube-lock.yaml")
	lock, err := os.ReadFile(graphPath)
	fresh := err != nil
	if fresh {
		lock = fixtureGraph(*sidecar, name, mode)
	}
	sidecar.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256(lock))
	if mode == "bad-digest" {
		sidecar.Digest = "sha256:invalid"
	}
	if err := os.MkdirAll(filepath.FromSlash(sidecar.Path), 0o700); err != nil {
		return err
	}
	if fresh && mode != "missing-graph" {
		if err := os.WriteFile(graphPath, lock, 0o600); err != nil {
			return err
		}
	}
	if mode != "missing-manifest" {
		return os.WriteFile(filepath.Join(sidecar.Path, "package.json"), []byte("{}\n"), 0o600)
	}
	return nil
}

func packageIntegrityFixture(mode string) string {
	digest := base64.StdEncoding.EncodeToString(make([]byte, sha512.Size))
	switch mode {
	case "integrity-without-prefix":
		return digest
	case "integrity-invalid-base64":
		return "sha512-" + digest + "!"
	case "integrity-short-digest":
		return "sha512-" + base64.StdEncoding.EncodeToString(make([]byte, sha256.Size))
	default:
		return "sha512-" + digest
	}
}

func TestInitializePinsNodeOnlyWhenTheProjectPinsNone(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	t.Setenv(lockResolverFixture, "pinned-mixed-lock")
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

func TestInitializeLocksTheLandminesPeerToThePinnedOxlint(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	t.Setenv(lockResolverFixture, "pinned-mixed-lock")
	const landmines = ".mise/locks/npm-interfere-landmines/0.3.2/aube-lock.yaml"
	files := []string{"mise.lock", landmines, ".mise/locks/npm-oxlint/" + pinnedOxlint + "/aube-lock.yaml"}
	var first map[string]string
	for run := range 2 {
		project := t.TempDir()
		writeInitFile(t, project, "index.ts", nil, 0o600)
		if code, stdout, stderr := invokeInit(t, bin, project); code != 0 {
			t.Fatalf("init exited %d; stdout %s, stderr %s", code, stdout, stderr)
		}
		got := map[string]string{}
		for _, name := range files {
			data, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(name)))
			if err != nil {
				t.Fatal(err)
			}
			got[name] = string(data)
		}
		if !strings.Contains(got[landmines], "(oxlint@"+pinnedOxlint+")") {
			t.Errorf("the landmines lock does not resolve Oxlint to %s:\n%s", pinnedOxlint, got[landmines])
		}
		for name, data := range got {
			if strings.Contains(data, newerOxlint) || strings.Contains(data, "overrides") {
				t.Errorf("%s names the newer Oxlint %s or keeps the override:\n%s", name, newerOxlint, data)
			}
		}
		if run == 0 {
			first = got
		} else if !maps.Equal(first, got) {
			t.Errorf("a second init wrote different lock files:\n%v\n%v", first, got)
		}
	}
}
