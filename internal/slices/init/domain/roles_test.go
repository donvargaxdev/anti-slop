package domain

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func invokeInitArgs(t *testing.T, bin, project string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, append([]string{"init"}, args...)...)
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

func TestInitDeclaresRolesFromFlags(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	project := t.TempDir()
	writeInitFile(t, project, "go.mod", []byte("module example.test/fixture // comment\n\ngo 1.22\n"), 0o600)
	writeInitFile(t, project, "core/core.go", []byte("package core\n"), 0o600)
	writeInitFile(t, project, "misc/misc.go", []byte("package misc\n"), 0o600)

	code, stdout, stderr := invokeInitArgs(t, bin, project, "--no-json")
	if code != 0 || !strings.Contains(stdout, "No roles are declared") {
		t.Fatalf("init without roles: %d; stdout %s, stderr %s", code, stdout, stderr)
	}

	code, stdout, stderr = invokeInitArgs(t, bin, project, "--no-json", "--roles", "domain=core", "--roles", "slices:misc=misc")
	if code != 0 {
		t.Fatalf("init with roles exited %d; stdout %s, stderr %s", code, stdout, stderr)
	}
	for _, want := range []string{"core: role domain", "misc: role slices, slice misc"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q: %s", want, stdout)
		}
	}
	data, err := os.ReadFile(filepath.Join(project, "anti-slop.yaml"))
	if err != nil || !strings.Contains(string(data), "example.test/fixture") {
		t.Fatalf("anti-slop.yaml: %q, %v", data, err)
	}

	code, stdout, stderr = invokeInitArgs(t, bin, project, "--json", "--roles", "cmd=cmd/*")
	if code != 0 || !strings.Contains(stdout, `"roles"`) {
		t.Fatalf("second init: %d; stdout %s, stderr %s", code, stdout, stderr)
	}
	again, err := os.ReadFile(filepath.Join(project, "anti-slop.yaml"))
	if err != nil || !strings.Contains(string(again), "core") || !strings.Contains(string(again), "cmd/*") {
		t.Fatalf("second init lost or missed roles: %q, %v", again, err)
	}
}

func TestInitRefusesBadRoleInput(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	cases := []struct {
		name    string
		files   map[string]string
		args    []string
		message string
	}{
		{"bad flag", map[string]string{"a.go": ""}, []string{"--roles", "nothing"}, "write it as role=glob"},
		{"no Go", map[string]string{"a.md": "x"}, []string{"--roles", "domain=a"}, "--roles needs Go source files"},
		{"bad config", map[string]string{"a.go": "", "anti-slop.yaml": "version: 9\n"}, nil, "anti-slop.yaml is invalid"},
		{"bad config version with flag", map[string]string{"a.go": "", "anti-slop.yaml": "version: 9\n"}, []string{"--roles", "domain=a"}, "anti-slop.yaml is invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			for name, content := range tc.files {
				writeInitFile(t, project, name, []byte(content), 0o600)
			}
			code, stdout, stderr := invokeInitArgs(t, bin, project, append([]string{"--no-json"}, tc.args...)...)
			if code == 0 || !strings.Contains(stderr, tc.message) {
				t.Fatalf("init exited %d, want a refusal naming %q; stdout %s, stderr %s", code, tc.message, stdout, stderr)
			}
			if _, err := os.Stat(filepath.Join(project, ".golangci.yml")); err == nil {
				t.Error("a refused init left configuration behind")
			}
		})
	}
}

func TestInitAssignsRolesByGlob(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	dirs := []string{"a", "a/b", "a/b/c", "abc", "ac", "x/domain", "domain", "docs/y", "svc/billing/api", "svc/users"}
	cases := []struct {
		name  string
		args  []string
		lines []string
	}{
		{"root and exact", []string{"domain=a"}, []string{"a: role domain", "a/b: role none", "abc: role none"}},
		{"star and question", []string{"adapters=a*c,a?"}, []string{"abc: role adapters", "ac: role adapters", "a: role none"}},
		{"double star", []string{"cmd=a/**"}, []string{"a: role cmd", "a/b: role cmd", "a/b/c: role cmd", "abc: role none"}},
		{"leading double star", []string{"domain=**/domain"}, []string{"x/domain: role domain", "domain: role domain", "a: role none"}},
		{"two roles in order", []string{"domain=a/**", "adapters=a/b"}, []string{"a/b: role domain", "a: role domain"}},
		{"slices", []string{"slices:billing=svc/billing/**", "slices:users=svc/users", "slices:users=svc/users"},
			[]string{"svc/billing/api: role slices, slice billing", "svc/users: role slices, slice users"}},
		{"slice in a role", []string{"domain=svc/**", "slices:billing=svc/billing/**"},
			[]string{"svc/billing/api: role domain, slice billing", "svc/users: role domain"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			writeInitFile(t, project, "go.mod", []byte("module example.test/m\n"), 0o600)
			for _, dir := range dirs {
				writeInitFile(t, project, dir+"/f.go", []byte("package f\n"), 0o600)
			}
			var args []string
			for _, v := range tc.args {
				args = append(args, "--roles", v)
			}
			code, stdout, stderr := invokeInitArgs(t, bin, project, append([]string{"--no-json"}, args...)...)
			if code != 0 {
				t.Fatalf("init exited %d; stdout %s, stderr %s", code, stdout, stderr)
			}
			for _, want := range tc.lines {
				if !strings.Contains("\n"+stdout, "\n"+want) {
					t.Errorf("stdout lacks the line %q: %s", want, stdout)
				}
			}
			again, _, _ := invokeInitArgs(t, bin, project, append([]string{"--no-json"}, args...)...)
			if again != 0 {
				t.Errorf("a second init exited %d", again)
			}
		})
	}
}

func TestInitRefusesInvalidRoleDeclarations(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	flags := []struct{ value, message string }{
		{"nothing", "write it as role=glob"},
		{"ui=a", `"ui" is not one of`},
		{"cmd:x=a", "only slices takes a slice name"},
		{"slices:bad name=a", `"bad name" is not a name`},
		{"slices:=a", "is not a name"},
		{"domain=", "is empty"},
		{"domain=a[b]", "uses a character no glob supports"},
		{"domain=a//b", "empty path segment"},
		{"domain=a/../b", "segment"},
		{"domain=a/./b", "segment"},
		{"domain=a**b", "mixes **"},
	}
	for _, tc := range flags {
		t.Run(tc.value, func(t *testing.T) {
			project := t.TempDir()
			writeInitFile(t, project, "a.go", []byte("package a\n"), 0o600)
			code, stdout, stderr := invokeInitArgs(t, bin, project, "--no-json", "--roles", tc.value)
			if code == 0 || !strings.Contains(stderr, tc.message) {
				t.Fatalf("init exited %d, want a refusal naming %q; stdout %s, stderr %s", code, tc.message, stdout, stderr)
			}
		})
	}
	files := []struct{ name, yaml, message string }{
		{"version", "version: 9\n", "version"},
		{"role name", "version: 1\ngo:\n  roles:\n    - name: ui\n      paths: [a]\n", `"ui"`},
		{"role twice", "version: 1\ngo:\n  roles:\n    - name: cmd\n      paths: [a]\n    - name: cmd\n      paths: [b]\n", "listed twice"},
		{"no paths", "version: 1\ngo:\n  roles:\n    - name: cmd\n      paths: []\n", "lists no glob"},
		{"bad glob", "version: 1\ngo:\n  roles:\n    - name: cmd\n      paths: [\"a[\"]\n", "paths[0]"},
		{"slice name", "version: 1\ngo:\n  slices:\n    - name: a b\n      paths: [a]\n", "go.slices[0].name"},
		{"slice twice", "version: 1\ngo:\n  slices:\n    - name: s\n      paths: [a]\n    - name: s\n      paths: [b]\n", "listed twice"},
	}
	for _, tc := range files {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			writeInitFile(t, project, "a.go", []byte("package a\n"), 0o600)
			writeInitFile(t, project, "anti-slop.yaml", []byte(tc.yaml), 0o600)
			code, stdout, stderr := invokeInitArgs(t, bin, project, "--no-json")
			if code == 0 || !strings.Contains(stderr, tc.message) {
				t.Fatalf("init exited %d, want a refusal naming %q; stdout %s, stderr %s", code, tc.message, stdout, stderr)
			}
		})
	}
}

func TestInitReplacesAndKeepsDeclaredRoles(t *testing.T) {
	bin := initBinary(t)
	installLockResolver(t)
	project := t.TempDir()
	writeInitFile(t, project, "a.go", []byte("package a\n"), 0o600)
	const existing = "version: 1\ngo:\n  module: old.example/m\n  roles:\n    - name: domain\n      paths: [old]\n    - name: cmd\n      paths: [\"cmd/*\"]\n  slices:\n    - name: a\n      paths: [old]\n    - name: b\n      paths: [keep]\n"
	writeInitFile(t, project, "anti-slop.yaml", []byte(existing), 0o600)
	code, stdout, stderr := invokeInitArgs(t, bin, project, "--no-json",
		"--roles", "domain=new", "--roles", "adapters=io", "--roles", "slices:a=new", "--roles", "slices:c=c")
	if code != 0 {
		t.Fatalf("init exited %d; stdout %s, stderr %s", code, stdout, stderr)
	}
	data, err := os.ReadFile(filepath.Join(project, "anti-slop.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"old.example/m", "cmd/*", "keep", "new", "io"} {
		if !strings.Contains(text, want) {
			t.Errorf("anti-slop.yaml lacks %q: %s", want, text)
		}
	}
	if strings.Contains(text, "- old") {
		t.Errorf("anti-slop.yaml keeps a replaced glob: %s", text)
	}
	if strings.Index(text, "name: domain") > strings.Index(text, "name: cmd") || strings.Index(text, "name: cmd") > strings.Index(text, "name: adapters") {
		t.Errorf("roles are not in the order existing, then added: %s", text)
	}
}
