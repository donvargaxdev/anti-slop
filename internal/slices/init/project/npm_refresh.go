// This file resolves the pinned npm tools against the live registry. Init never runs it: only
// RefreshNPMLocks does, through tools/refresh-npm-locks, to rewrite the locks under templates/npm
// that npm.go ships.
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
	// mise resolves a peer dependency to the newest release npm has, so the landmines lock
	// would change with every Oxlint release. A user-level npmrc, which mise reads, overrides the
	// peer to the pinned Oxlint for this resolution only.
	if err := root.WriteFile(userNpmrc, oxlintOverride(), 0o600); err != nil {
		return "", err
	}
	npmrc := filepath.Join(dir, userNpmrc)
	if _, err := runMise(exec.CommandContext(ctx, "mise", "lock"), dir, npmrc); err != nil {
		return "", err
	}
	list, err := runMise(exec.CommandContext(ctx, "mise", "lock", "--sidecars", "--json"), dir, npmrc)
	if err != nil {
		return "", err
	}
	if err := dropOverrides(root, list); err != nil {
		return "", err
	}
	// The graphs are edited, so mise accepts them and records their new digests. A graph that
	// the pin left out of date would be resolved again, so addSidecars checks the peer.
	if _, err := runMise(exec.CommandContext(ctx, "mise", "lock"), dir, npmrc); err != nil {
		return "", err
	}
	list, err = runMise(exec.CommandContext(ctx, "mise", "lock", "--sidecars", "--json"), dir, npmrc)
	if err != nil {
		return "", err
	}
	if err := addSidecars(root, list, generated); err != nil {
		return "", err
	}
	lock, err := root.ReadFile("mise.lock")
	return string(lock), err
}

func runMise(cmd *exec.Cmd, dir, npmrc string) ([]byte, error) {
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(),
		"NPM_CONFIG_USERCONFIG="+npmrc,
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
	want := lockedTools()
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

// sidecarLock returns the aube-lock.yaml path of a sidecar mise reported, or an error when the
// report names a path outside mise's locks directory.
func sidecarLock(sidecar graph) (string, error) {
	parent := path.Dir(sidecar.Path)
	insideLocks := path.Dir(parent) == ".mise/locks"
	versionMatches := path.Base(sidecar.Path) == sidecar.Version
	if sidecar.Graph != "aube" || !insideLocks || !strings.HasPrefix(path.Base(parent), "npm-") || !versionMatches || path.Clean(sidecar.Path) != sidecar.Path {
		return "", fmt.Errorf("invalid mise sidecar for %s", sidecar.Tool)
	}
	return path.Join(sidecar.Path, "aube-lock.yaml"), nil
}

// lockedTools are the npm tools whose graphs init keeps.
func lockedTools() map[string]bool {
	return map[string]bool{"npm:oxlint": true, "npm:@interfere/landmines": true}
}

// userNpmrc is the name of the npmrc file, in the lock workspace, that mise reads as the user's.
const userNpmrc = "user.npmrc"

// oxlintOverride is the npmrc that pins every oxlint in a resolved graph, a peer included, to
// init's Oxlint version.
func oxlintOverride() []byte {
	pins, _ := json.Marshal(map[string]string{"oxlint": oxlintVersion})
	return append([]byte("overrides="), append(pins, '\n')...)
}

// dropOverrides removes the overrides section from each sidecar graph. The pin is already
// applied to the graph, and mise installs from a graph only when its overrides match the
// tool's package.json, which holds none.
func dropOverrides(root *os.Root, data []byte) error {
	want := lockedTools()
	var reports []struct {
		Lockfile string
		Sidecars []graph
	}
	if err := json.Unmarshal(data, &reports); err != nil {
		return fmt.Errorf("read mise sidecar list: %w", err)
	}
	for _, report := range reports {
		if report.Lockfile != "mise.lock" {
			continue
		}
		for _, sidecar := range report.Sidecars {
			if !want[sidecar.Tool] {
				continue
			}
			lockPath, err := sidecarLock(sidecar)
			if err != nil {
				return err
			}
			raw, err := root.ReadFile(lockPath)
			if err != nil {
				return err
			}
			if err := root.WriteFile(lockPath, withoutOverrides(raw), 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

// withoutOverrides drops the top-level overrides key of an aube lock, its indented lines and the
// blank line after them.
func withoutOverrides(raw []byte) []byte {
	body, terminated := strings.CutSuffix(string(raw), "\n")
	var kept []string
	skipping := false
	for line := range strings.SplitSeq(body, "\n") {
		text := strings.TrimRight(line, "\r")
		switch {
		case text == "overrides:":
			skipping = true
		case skipping && (strings.HasPrefix(text, " ") || text == ""):
			skipping = text != ""
		default:
			skipping = false
			kept = append(kept, line)
		}
	}
	out := strings.Join(kept, "\n")
	if terminated {
		out += "\n"
	}
	return []byte(out)
}

func addSidecar(root *os.Root, sidecar graph, generated files) error {
	lockPath, err := sidecarLock(sidecar)
	if err != nil {
		return err
	}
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
	if err := verifyPeer(sidecar.Tool, normalized, lockPath); err != nil {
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

// verifyPeer fails when the Landmines graph resolves Oxlint to anything but init's pin.
func verifyPeer(tool string, raw []byte, lockPath string) error {
	if tool != "npm:@interfere/landmines" {
		return nil
	}
	if !bytes.Contains(raw, []byte("(oxlint@"+oxlintVersion+")")) {
		return fmt.Errorf("%s does not resolve Oxlint to the pinned %s", lockPath, oxlintVersion)
	}
	return nil
}

// RefreshNPMLocks resolves the pinned npm tools against the live registry and rewrites, in
// the folder named by templates, the locks that npm.go ships. It is the one step that moves
// them forward, and runs through tools/refresh-npm-locks.
func RefreshNPMLocks(ctx context.Context, templates string) error {
	generated := files{}
	lock, err := npmLock(ctx, generated)
	if err != nil {
		return err
	}
	write := func(name string, data []byte) error {
		return os.WriteFile(filepath.Join(templates, filepath.FromSlash(name)), data, 0o644)
	}
	if err := write("mise.lock", []byte(strings.TrimRight(lock, "\n")+"\n")); err != nil {
		return err
	}
	for folder, dir := range map[string]string{
		"oxlint":    ".mise/locks/npm-oxlint/" + oxlintVersion,
		"landmines": ".mise/locks/npm-interfere-landmines/" + landminesVersion,
	} {
		for _, name := range []string{"aube-lock.yaml", "package.json"} {
			if err := write(folder+"/"+name, generated[dir+"/"+name]); err != nil {
				return err
			}
		}
	}
	return nil
}
