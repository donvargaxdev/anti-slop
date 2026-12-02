package project

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

const hooksBanner = "# Written by anti-slop init. Git runs the hooks named anti-slop-pre-commit and\n" +
	"# anti-slop-pre-push (Git 2.54 or later); init rewrites those two and keeps the rest.\n"

// hookNoop is the command of an event no detected language adds a command to.
const hookNoop = ":"

// hookArguments ends every command: Git runs a hook's command by the shell with
// the event's arguments appended, such as the remote of a push, and a comment
// keeps the commands from taking them as theirs.
const hookArguments = " #"

type hookBlock struct {
	name, event string
	commands    []string
}

func hookBlocks(hooks port.Hooks) []hookBlock {
	return []hookBlock{
		{port.PreCommitHook, "pre-commit", hooks.PreCommit},
		{port.PrePushHook, "pre-push", hooks.PrePush},
	}
}

func (b hookBlock) header() string {
	return `[hook "` + b.name + `"]`
}

// text is the section as Git writes it: the event, and the commands run in order
// and stopping at the first that fails.
func (b hookBlock) text() string {
	command := hookNoop
	if len(b.commands) > 0 {
		command = strings.Join(b.commands, " && ")
	}
	return b.header() + "\n\tevent = " + b.event + "\n\tcommand = " + quoteConfig(command+hookArguments) + "\n"
}

// quoteConfig writes value as a double-quoted Git configuration value.
func quoteConfig(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}

// mergeHooks puts the hooks init owns into the configuration file existing holds:
// each replaces its own section where it stands, or is added at the end, and
// every other line stays.
func mergeHooks(existing []byte, hooks port.Hooks) []byte {
	blocks := hookBlocks(hooks)
	var out strings.Builder
	if len(existing) == 0 {
		out.WriteString(hooksBanner)
	}
	written := make(map[string]bool)
	skipping, continued := false, false
	for line := range strings.Lines(string(existing)) {
		if !continued && strings.HasPrefix(strings.TrimSpace(line), "[") {
			skipping = false
			if block, owned := ownedSection(blocks, line); owned {
				skipping = true
				if !written[block.name] {
					written[block.name] = true
					out.WriteString(block.text())
				}
			}
		}
		continued = endsContinued(line)
		if !skipping {
			out.WriteString(line)
		}
	}
	if text := out.String(); text != "" && !strings.HasSuffix(text, "\n") {
		out.WriteString("\n")
	}
	for _, block := range blocks {
		if !written[block.name] {
			out.WriteString(block.text())
		}
	}
	return []byte(out.String())
}

// ownedSection is the block whose section line begins with.
func ownedSection(blocks []hookBlock, line string) (hookBlock, bool) {
	line = strings.TrimSpace(line)
	for _, block := range blocks {
		header := block.header()
		if len(line) >= len(header) && strings.EqualFold(line[:len(header)], header) {
			return block, true
		}
	}
	return hookBlock{}, false
}

// endsContinued is whether line ends in a backslash that continues it, so the
// next line is part of its value and not a section line.
func endsContinued(line string) bool {
	trimmed := strings.TrimRight(line, "\r\n")
	slashes := len(trimmed) - len(strings.TrimRight(trimmed, `\`))
	return slashes%2 == 1
}

// planHooks reads the hooks file the project has and merges the hooks into it,
// taking the fresh one out of generated. It writes nothing.
func planHooks(root configurationRoot, generated files, stacks port.Stacks) (fileMerge, error) {
	delete(generated, port.HooksFile)
	if stacks.Hooks == nil {
		return fileMerge{action: keep}, nil
	}
	if err := checkParents(root, port.HooksFile); err != nil {
		return fileMerge{}, err
	}
	info, err := root.Lstat(port.HooksFile)
	missing := errors.Is(err, fs.ErrNotExist)
	switch {
	case missing:
		return fileMerge{name: port.HooksFile, action: create, data: mergeHooks(nil, *stacks.Hooks)}, nil
	case err != nil:
		return fileMerge{}, err
	case !info.Mode().IsRegular():
		return fileMerge{}, errors.New(port.HooksFile + " must be a regular file")
	}
	existing, err := root.ReadFile(port.HooksFile)
	if err != nil {
		return fileMerge{}, err
	}
	data := mergeHooks(existing, *stacks.Hooks)
	if bytes.Equal(data, existing) {
		return fileMerge{action: keep}, nil
	}
	return fileMerge{name: port.HooksFile, action: replace, data: data}, nil
}

// gitEnvironment is the environment Git runs in for the project: the caller's,
// less the variables that would point Git at another repository.
func gitEnvironment() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_CEILING_DIRECTORIES":
			continue
		}
		env = append(env, entry)
	}
	return env
}

// git runs Git in dir and returns its standard output.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = gitEnvironment()
	out, err := cmd.Output()
	return string(out), err
}

// includeHooks has the project's local Git configuration include the hooks file,
// once. A project that is not the top of a Git work tree, or a machine without
// Git, has nothing to include it in, and the file is left for a later init.
func includeHooks(ctx context.Context, dir string) error {
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil
	}
	top = strings.TrimSpace(top)
	same, err := sameDirectory(dir, top)
	if err != nil || !same {
		return err
	}
	// It exits 1 when there is no include.path, which is not a failure.
	included, _ := git(ctx, dir, "config", "--local", "--get-all", "include.path")
	target := path.Join(filepath.ToSlash(top), port.HooksFile)
	for value := range strings.Lines(included) {
		switch strings.TrimSpace(value) {
		case target, "../" + port.HooksFile:
			return nil
		}
	}
	_, err = git(ctx, dir, "config", "--local", "--add", "include.path", target)
	return err
}

func sameDirectory(a, b string) (bool, error) {
	a, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	first, err := filepath.EvalSymlinks(a)
	if err != nil {
		return false, err
	}
	second, err := filepath.EvalSymlinks(b)
	if err != nil {
		return false, err
	}
	return filepath.Clean(first) == filepath.Clean(second), nil
}
