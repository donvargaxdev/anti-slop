package project

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"
)

type graph struct {
	Tool, Version, Graph, Path, Digest string
}

func npmLock(ctx context.Context, generated files) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "anti-slop-lock-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return lockInWorkspace(ctx, dir, generated)
}

func lockInWorkspace(ctx context.Context, dir string, generated files) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	config := "min_version = \"" + minimumMise + "\"\n[tools]\n" + nodeTool + typeScriptTools +
		"\n[settings]\nlockfile = true\nminimum_release_age = \"7d\"\n" + npmSettings
	if err := root.WriteFile("mise.toml", []byte(config), 0o600); err != nil {
		return "", err
	}
	if _, err := runMise(exec.CommandContext(ctx, "mise", "lock"), dir); err != nil {
		return "", err
	}
	list, err := runMise(exec.CommandContext(ctx, "mise", "lock", "--sidecars", "--json"), dir)
	if err != nil {
		return "", err
	}
	if err := addSidecars(root, list, generated); err != nil {
		return "", err
	}
	lock, err := root.ReadFile("mise.lock")
	return string(lock), err
}

func runMise(cmd *exec.Cmd, dir string) ([]byte, error) {
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(),
		"AUBE_MINIMUM_RELEASE_AGE_STRICT=true",
		"MISE_CEILING_PATHS="+filepath.Dir(dir),
		"MISE_TRUSTED_CONFIG_PATHS="+dir,
		"MISE_GLOBAL_CONFIG_FILE="+filepath.Join(dir, "global.toml"),
		"MISE_SYSTEM_CONFIG_FILE="+filepath.Join(dir, "system.toml"),
		"MISE_LOCKED=0",
		"MISE_QUIET=1",
		"NO_COLOR=1")
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	if err != nil {
		var detail string
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			if tail := toolErrorTail(exit.Stderr); tail != "" {
				detail = ": " + tail
			}
		}
		return nil, fmt.Errorf("mise %s could not resolve the TypeScript tool pins: %w%s", strings.Join(cmd.Args[1:], " "), err, detail)
	}
	return out, nil
}

// toolErrorLines is how many of a failed tool's last stderr lines the problem message shows.
const toolErrorLines = 5

// toolErrorTail returns the last lines of a tool's stderr on one line, without control
// characters, since the output is untrusted.
func toolErrorTail(stderr []byte) string {
	var lines []string
	for line := range strings.SplitSeq(string(stderr), "\n") {
		line = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, line)
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) > toolErrorLines {
		lines = lines[len(lines)-toolErrorLines:]
	}
	return strings.Join(lines, "; ")
}

func addSidecars(root *os.Root, data []byte, generated files) error {
	var reports []struct {
		Lockfile string
		Sidecars []graph
	}
	if err := json.Unmarshal(data, &reports); err != nil {
		return fmt.Errorf("read mise sidecar list: %w", err)
	}
	want := map[string]bool{"npm:oxlint": true, "npm:@interfere/landmines": true}
	for _, report := range reports {
		if report.Lockfile != "mise.lock" {
			continue
		}
		for _, sidecar := range report.Sidecars {
			if !want[sidecar.Tool] {
				continue
			}
			if err := addSidecar(root, sidecar, generated); err != nil {
				return err
			}
			delete(want, sidecar.Tool)
		}
	}
	for tool := range want {
		return fmt.Errorf("mise.lock has no aube sidecar for %s", tool)
	}
	return nil
}

func addSidecar(root *os.Root, sidecar graph, generated files) error {
	parent := path.Dir(sidecar.Path)
	insideLocks := path.Dir(parent) == ".mise/locks"
	versionMatches := path.Base(sidecar.Path) == sidecar.Version
	if sidecar.Graph != "aube" || !insideLocks || !strings.HasPrefix(path.Base(parent), "npm-") || !versionMatches || path.Clean(sidecar.Path) != sidecar.Path {
		return fmt.Errorf("invalid mise sidecar for %s", sidecar.Tool)
	}
	lockPath := path.Join(sidecar.Path, "aube-lock.yaml")
	raw, err := root.ReadFile(lockPath)
	if err != nil {
		return err
	}
	normalized := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	if fmt.Sprintf("sha256:%x", sha256.Sum256(normalized)) != sidecar.Digest {
		return fmt.Errorf("mise.lock checksum does not match %s", lockPath)
	}
	if err := verifyPackages(normalized, lockPath); err != nil {
		return err
	}
	manifest := path.Join(sidecar.Path, "package.json")
	generated[manifest], err = root.ReadFile(manifest)
	generated[lockPath] = raw
	return err
}

func verifyPackages(raw []byte, lockPath string) error {
	var lock struct {
		Packages map[string]struct {
			Resolution struct{ Integrity string }
		}
	}
	if err := yaml.Unmarshal(raw, &lock); err != nil {
		return fmt.Errorf("read %s: %w", lockPath, err)
	}
	if len(lock.Packages) == 0 {
		return fmt.Errorf("%s has no resolved packages", lockPath)
	}
	for name, pkg := range lock.Packages {
		value, ok := strings.CutPrefix(pkg.Resolution.Integrity, "sha512-")
		digest, err := base64.StdEncoding.DecodeString(value)
		if !ok || err != nil || len(digest) != 64 {
			return fmt.Errorf("%s is missing SHA-512 integrity for %s", lockPath, name)
		}
	}
	return nil
}
