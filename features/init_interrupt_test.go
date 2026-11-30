//go:build unix

package features

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestInitializeInterruptsToolResolution(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	fixture := t.TempDir()
	bin, err := build(root, fixture)
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "index.ts"), []byte("export {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := interruptInit(t, bin, project, fixture)
	if code != 130 {
		t.Fatalf("init exited %d, want 130; stdout %s, stderr %s", code, stdout, stderr)
	}
	var response struct {
		Problems []struct{ Rule string }
	}
	if err := json.Unmarshal(stdout, &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Problems) != 1 || response.Problems[0].Rule != "interrupted" || len(stderr) != 0 {
		t.Errorf("expected one JSON interrupt diagnostic; stdout %s, stderr %s", stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(project, "mise.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no mise.toml after interruption, stat returned %v", err)
	}
}

func interruptInit(t *testing.T, bin, project, fixture string) (int, []byte, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	fifo := filepath.Join(fixture, "ready")
	if out, err := exec.CommandContext(ctx, "mkfifo", fifo).CombinedOutput(); err != nil {
		t.Fatalf("create readiness pipe: %v\n%s", err, out)
	}
	pipe, err := os.OpenFile(fifo, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pipe.Close() }()
	resolver := []byte("#!/bin/sh\nprintf x > \"$INIT_FIXTURE_READY\"\nexec sleep 30\n")
	if err := os.WriteFile(filepath.Join(fixture, "mise"), resolver, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, "init", "--json")
	cmd.Dir = project
	cmd.Env = append(cmd.Environ(), "PATH="+fixture+string(os.PathListSeparator)+os.Getenv("PATH"),
		"INIT_FIXTURE_READY="+fifo)
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ready := make(chan error, 1)
	go func() {
		var marker [1]byte
		_, err := io.ReadFull(pipe, marker[:])
		ready <- err
	}()
	select {
	case err = <-done:
	case err = <-ready:
		if err == nil {
			err = cmd.Process.Signal(os.Interrupt)
		}
		if err != nil {
			cancel()
			<-done
			t.Fatalf("interrupt init: %v", err)
		}
		err = <-done
	}
	if ctx.Err() != nil {
		t.Fatalf("init did not complete the interrupt fixture: %v", ctx.Err())
	}
	if err == nil {
		return 0, stdout.Bytes(), stderr.Bytes()
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("wait for init: %v", err)
	}
	return exit.ExitCode(), stdout.Bytes(), stderr.Bytes()
}
