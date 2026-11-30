package domain

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChangesPortContract(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	root := filepath.Join("..", "..", "..", "..")
	bin := filepath.Join(t.TempDir(), "anti-slop.exe")
	build := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", bin, "./cmd/anti-slop")
	build.Dir = root
	runContractCommand(t, build)

	project := t.TempDir()
	initContractRepository(t, ctx, project)
	cmd := exec.CommandContext(ctx, bin, "new-tools", "--base", "HEAD^")
	cmd.Dir = project
	cmd.Env = contractGitEnv(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "tools/bin/new-check: new-tools:") {
		t.Fatalf("expected a report-only finding for tools/bin/new-check, got %v\n%s", err, out)
	}

	args := []string{"test", "-count=1"}
	dir := os.Getenv("ANTI_SLOP_TEST_COVER_DIR")
	if dir == "" {
		dir = os.Getenv("GOCOVERDIR")
	}
	if dir != "" {
		mode := testing.CoverMode()
		if mode == "" {
			mode = "atomic"
		}
		args = append(args, "-covermode="+mode, "-coverpkg=./internal/slices/new-tools/domain")
	}
	args = append(args, "./internal/slices/new-tools/domain/testdata/changescontract")
	if dir != "" {
		args = append(args, "-args", "-test.gocoverdir="+dir)
	}
	contract := exec.CommandContext(ctx, "go", args...)
	contract.Dir = root
	contract.Env = contractGitEnv(contract)
	runContractCommand(t, contract)
}

func initContractRepository(t *testing.T, ctx context.Context, project string) {
	t.Helper()
	git := func(args ...string) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = project
		cmd.Env = contractGitEnv(cmd)
		runContractCommand(t, cmd)
	}
	git("init", "--quiet")
	git("commit", "--quiet", "--allow-empty", "-m", "base")
	const script = "tools/bin/new-check"
	filename := filepath.Join(project, filepath.FromSlash(script))
	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	git("add", "--chmod=+x", "--", script)
	git("commit", "--quiet", "-m", "add a check")
}

func contractGitEnv(cmd *exec.Cmd) []string {
	var env []string
	for _, entry := range cmd.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(strings.ToUpper(name), "GIT_") {
			env = append(env, entry)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=anti-slop tests", "GIT_AUTHOR_EMAIL=tests@localhost",
		"GIT_COMMITTER_NAME=anti-slop tests", "GIT_COMMITTER_EMAIL=tests@localhost")
}

func runContractCommand(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %v\n%s", cmd.Args, err, out)
	}
}
