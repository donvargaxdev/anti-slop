package domain_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The Layering policy is read through init, which is where the roles reach it.
// The test builds the command line, with coverage when the measurement asks
// for it, so the domain's own tests reach the policy it writes.
func TestInitWritesLayersOfDeclaredRolesAndSkipsPatternDirectories(t *testing.T) {
	bin := layeringBinary(t)
	project := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":                        "module example.invalid/layering\n\ngo 1.27\n",
		"app/main.go":                   "package main\n\nfunc main() {}\n",
		"internal/billing/billing.go":   "package billing\n",
		"internal/shipping/shipping.go": "package shipping\n",
		"internal/domain/d.go":          "package domain\n",
		"internal/shared/s.go":          "package shared\n",
		"internal/[odd]/o.go":           "package odd\n",
		"internal/{odd}/o.go":           "package odd\n",
	} {
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "init", "--json",
		"--roles", "features:billing=internal/billing", "--roles", "features:shipping=internal/shipping",
		"--roles", "core=internal/domain", "--roles", "entry=app")
	cmd.Dir = project
	cmd.Env = append(cmd.Environ(), "GOCOVERDIR="+layeringCoverageDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(project, ".anti-slop", "go-arch-lint.yml"))
	if err != nil {
		t.Fatalf("init wrote no import policy: %v", err)
	}
	policy := string(data)
	for _, want := range []string{`"feature-billing":`, `"feature-shipping":`, `"core":`, `"unassigned":`, `"entry":`, "anyProjectDeps: true"} {
		if !strings.Contains(policy, want) {
			t.Errorf("the import policy lacks %s:\n%s", want, policy)
		}
	}
	for _, odd := range []string{"[odd]", "{odd}"} {
		if strings.Contains(policy, odd) {
			t.Errorf("the import policy names the directory %s, which no tool reads as itself:\n%s", odd, policy)
		}
	}
}

func layeringCoverageDir() string {
	if dir := os.Getenv("ANTI_SLOP_TEST_COVER_DIR"); dir != "" {
		return dir
	}
	return os.Getenv("GOCOVERDIR")
}

func layeringBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "anti-slop.exe")
	args := []string{"build", "-buildvcs=false", "-o", bin}
	if layeringCoverageDir() != "" {
		mode := testing.CoverMode()
		if mode == "" {
			mode = "atomic"
		}
		args = append(args, "-cover", "-covermode="+mode)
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

// Core's third-party packages come from anti-slop.yaml: the policy names them as
// vendors only core may use, and a core that names none has no vendors.
func TestInitNamesTheThirdPartyPackagesCoreMayImport(t *testing.T) {
	bin := layeringBinary(t)
	for name, tc := range map[string]struct {
		extra string
		wants []string
		lacks []string
	}{
		"none named": {"  core_imports: []\n", nil, []string{"vendors:", "canUse"}},
		"named": {"  core_imports:\n    - github.com/shopspring/decimal\n  core_test_imports:\n    - pgregory.net/rapid\n",
			[]string{"vendors:\n", `- "github.com/shopspring/decimal/**"`, `- "pgregory.net/rapid"`, "    canUse:\n", `"core":`}, nil},
	} {
		project := t.TempDir()
		files := map[string]string{
			"go.mod":               "module example.invalid/vendors\n\ngo 1.27\n",
			"internal/domain/d.go": "package domain\n",
			"app/main.go":          "package main\n\nfunc main() {}\n",
			"anti-slop.yaml":       "version: 1\ngo:\n  roles:\n    - name: core\n      paths:\n        - internal/domain\n    - name: entry\n      paths:\n        - app\n" + tc.extra,
		}
		for file, content := range files {
			path := filepath.Join(project, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		cmd := exec.CommandContext(ctx, bin, "init", "--json")
		cmd.Dir = project
		cmd.Env = append(cmd.Environ(), "GOCOVERDIR="+layeringCoverageDir())
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("%s: init: %v\n%s", name, err, out)
		}
		data, err := os.ReadFile(filepath.Join(project, ".anti-slop", "go-arch-lint.yml"))
		if err != nil {
			t.Fatalf("%s: init wrote no import policy: %v", name, err)
		}
		for _, want := range tc.wants {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s: the policy lacks %q:\n%s", name, want, data)
			}
		}
		for _, lack := range tc.lacks {
			if strings.Contains(string(data), lack) {
				t.Errorf("%s: the policy has %q:\n%s", name, lack, data)
			}
		}
	}
}
