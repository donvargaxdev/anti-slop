// Command shared-files reports a change that adds an init check and also edits a file
// every check shares. Issue #52 settled that adding a check to init touches no shared
// file: a check registers itself from files of its own, and each of the four shared
// files below once held a per-check list that made every two init changes conflict.
// The tests in internal/slices/init freeze the content of those files; this report says,
// on the pull request, which edits of one change broke the rule.
//
//	go run ./tools/bin/shared-files -base <revision>
//
// -base defaults to $ANTI_SLOP_MERGE_BASE, the merge base the lint task gives Reviewdog,
// so the report compares the commits every other linter judges. It compares that commit
// with HEAD by their committed Git trees, as `anti-slop new-tools` does (decision 18):
// nothing of the working tree is read, and no program of the change is run.
//
// A change adds a check when it adds a file to docs/init-checks other than its README, or
// a Go file to internal/slices/init/project, tests aside, that registers a check. For
// each shared file such a change edits (changes, adds or removes), one line is printed,
// in the form Reviewdog reads with the errorformat "%f: shared-files: %m":
//
//	MAP.md: shared-files: this change adds the check docs/init-checks/x.md and also edits ...
//
// The report only warns: findings exit 0. Exit status: 0 with or without findings, 2 a
// usage error or Git could not read a commit. It imports nothing but the standard library.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	checkDocs    = "docs/init-checks"
	checkSources = "internal/slices/init/project"
	registration = "register(check{"
)

// shared are the files a check must not edit.
var shared = []string{
	"internal/slices/init/port/project.go",
	"internal/slices/init/domain/init.go",
	"MAP.md",
	"docs/init.md",
}

// tree maps the path of each file of a commit to its Git object.
type tree map[string]string

// added are the files of a change that make it add a check: a file of docs/init-checks
// other than the README, and a Go source of the project adapter, tests aside, that
// registers a check. read gives a file's contents from the commit that holds it.
func added(before, after tree, read func(name string) ([]byte, error)) ([]string, error) {
	var out []string
	for _, name := range slices.Sorted(mapKeys(after)) {
		if _, had := before[name]; had {
			continue
		}
		dir, base := path.Dir(name), path.Base(name)
		switch {
		case dir == checkDocs && strings.HasSuffix(base, ".md") && base != "README.md":
			out = append(out, name)
		case dir == checkSources && strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, "_test.go"):
			body, err := read(name)
			if err != nil {
				return nil, err
			}
			if bytes.Contains(body, []byte(registration)) {
				out = append(out, name)
			}
		}
	}
	return out, nil
}

func mapKeys(t tree) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for name := range t {
			if !yield(name) {
				return
			}
		}
	}
}

// report is one line for each shared file the change edits, when it adds a check, and
// nothing otherwise.
func report(before, after tree, read func(name string) ([]byte, error)) ([]string, error) {
	checks, err := added(before, after, read)
	if err != nil || len(checks) == 0 {
		return nil, err
	}
	var lines []string
	for _, name := range shared {
		if before[name] == after[name] {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: shared-files: this change adds %s and also edits %s, which every check shares; "+
			"a check supplies what it needs from its own files (issue #52, docs/init-checks/README.md)",
			quote(name), strings.Join(quoteAll(checks), ", "), quote(name)))
	}
	return lines, nil
}

// quote keeps a path with a control character on one line.
func quote(name string) string {
	if strings.ContainsFunc(name, unicode.IsControl) {
		return strconv.Quote(name)
	}
	return name
}

func quoteAll(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = quote(name)
	}
	return out
}

// repository reads the committed trees of one Git repository.
type repository struct{ dir string }

func (r repository) git(ctx context.Context, args ...string) ([]byte, error) {
	flags := []string{"--no-pager", "--no-replace-objects", "--literal-pathspecs"}
	cmd := exec.CommandContext(ctx, "git", append(flags, args...)...) //nolint:gosec // Git reads local objects, with revision options terminated and paths literal.
	cmd.Dir = r.dir
	cmd.Env = append(cmd.Environ(), "NO_COLOR=1", "GIT_NO_LAZY_FETCH=1")
	return cmd.Output()
}

// tree is the regular files of revision under the directories the rule looks at.
func (r repository) tree(ctx context.Context, revision string) (tree, error) {
	args := []string{"ls-tree", "-rz", "--full-tree", revision, "--", checkDocs + "/", checkSources + "/"}
	out, err := r.git(ctx, append(args, shared...)...)
	if err != nil {
		return nil, err
	}
	files := make(tree)
	for record := range strings.SplitSeq(string(out), "\x00") {
		if record == "" {
			continue
		}
		header, name, found := strings.Cut(record, "\t")
		fields := strings.Fields(header)
		if !found || len(fields) != 3 {
			return nil, errors.New("unexpected Git tree entry")
		}
		if fields[0] == "100644" || fields[0] == "100755" {
			files[name] = fields[2]
		}
	}
	return files, nil
}

func (r repository) lines(ctx context.Context, base string) ([]string, error) {
	revision, err := r.git(ctx, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return nil, err
	}
	before, err := r.tree(ctx, strings.TrimSpace(string(revision)))
	if err != nil {
		return nil, err
	}
	after, err := r.tree(ctx, "HEAD")
	if err != nil {
		return nil, err
	}
	return report(before, after, func(name string) ([]byte, error) {
		return r.git(ctx, "cat-file", "blob", after[name])
	})
}

// run is the program, with the environment and streams it is given.
func run(ctx context.Context, args []string, getenv func(string) string, dir string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("shared-files", flag.ContinueOnError)
	flags.SetOutput(stderr)
	base := flags.String("base", getenv("ANTI_SLOP_MERGE_BASE"), "Git revision to compare with HEAD (default $ANTI_SLOP_MERGE_BASE)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *base == "" || strings.ContainsAny(*base, "\x00\r\n") || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "shared-files: -base must name a Git revision and no argument is taken")
		return 2
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	lines, err := repository{dir}.lines(bounded, *base)
	if err != nil {
		fmt.Fprintf(stderr, "shared-files: the Git commits could not be read: %v\n", err)
		return 2
	}
	for _, line := range lines {
		fmt.Fprintln(stdout, line)
	}
	return 0
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, ".", os.Stdout, os.Stderr))
}
