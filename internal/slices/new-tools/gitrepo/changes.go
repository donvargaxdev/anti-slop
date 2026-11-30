package gitrepo

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"os/exec"
	"path"
	"strings"
	"time"

	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/domain"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
)

type Repository struct {
	Dir string
}

type entry struct {
	path   string
	mode   string
	object string
}

func (r Repository) Read(ctx context.Context, base, decisionsDir string) (port.Snapshot, port.Failure) {
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	snapshot, err := r.read(bounded, base, decisionsDir)
	if ctx.Err() != nil {
		return port.Snapshot{}, &port.Cancelled{}
	}
	if err != nil {
		return port.Snapshot{}, &port.Unavailable{}
	}
	return snapshot, nil
}

func (r Repository) read(ctx context.Context, base, decisionsDir string) (port.Snapshot, error) {
	revision, err := r.git(ctx, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return port.Snapshot{}, err
	}
	before, err := r.tree(ctx, strings.TrimSpace(string(revision)), decisionsDir)
	if err != nil {
		return port.Snapshot{}, err
	}
	after, err := r.tree(ctx, "HEAD", decisionsDir)
	if err != nil {
		return port.Snapshot{}, err
	}
	paths := make(map[string]bool, len(before))
	for _, old := range before {
		paths[old.path] = true
	}
	var snapshot port.Snapshot
	directories := make(map[string]bool)
	for _, current := range after {
		if paths[current.path] || !current.regular() {
			continue
		}
		if !current.candidate(decisionsDir) {
			continue
		}
		file, err := r.file(ctx, current)
		if err != nil {
			return port.Snapshot{}, err
		}
		snapshot.Added = append(snapshot.Added, file)
		if file.Package == "main" {
			directories[path.Dir(file.Path)] = true
		}
	}
	for _, old := range before {
		if !old.toolGo() || !directories[path.Dir(old.path)] {
			continue
		}
		file, err := r.file(ctx, old)
		if err != nil {
			return port.Snapshot{}, err
		}
		snapshot.BaseGo = append(snapshot.BaseGo, file)
	}
	return snapshot, nil
}

func (r Repository) tree(ctx context.Context, revision, decisionsDir string) ([]entry, error) {
	out, err := r.git(ctx, "ls-tree", "-rz", "--full-tree", revision, "--", domain.ToolsDir+"/", decisionsDir+"/")
	if err != nil {
		return nil, err
	}
	var entries []entry
	for record := range strings.SplitSeq(string(out), "\x00") {
		if record == "" {
			continue
		}
		header, name, found := strings.Cut(record, "\t")
		fields := strings.Fields(header)
		if !found || len(fields) != 3 {
			return nil, errors.New("unexpected Git tree entry")
		}
		entries = append(entries, entry{path: name, mode: fields[0], object: fields[2]})
	}
	return entries, nil
}

func (e entry) regular() bool {
	return e.mode == "100644" || e.mode == "100755"
}

func (e entry) toolGo() bool {
	name := path.Base(e.path)
	goSource := strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
	ignored := strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")
	return e.regular() && e.under(domain.ToolsDir) && goSource && !ignored
}

func (e entry) candidate(decisionsDir string) bool {
	switch {
	case e.toolGo(), e.under(domain.ToolsDir) && e.mode == "100755":
		return true
	default:
		return e.under(decisionsDir) && strings.HasSuffix(e.path, ".md")
	}
}

func (e entry) under(dir string) bool {
	return strings.HasPrefix(e.path, dir+"/")
}

func (r Repository) file(ctx context.Context, e entry) (port.File, error) {
	body, err := r.git(ctx, "cat-file", "blob", e.object)
	if err != nil {
		return port.File{}, err
	}
	file := port.File{Path: e.path, Executable: e.mode == "100755", Content: body}
	if e.toolGo() {
		parsed, err := parser.ParseFile(token.NewFileSet(), e.path, body, parser.PackageClauseOnly)
		if err == nil {
			file.Package = parsed.Name.Name
		}
	}
	return file, nil
}

func (r Repository) git(ctx context.Context, args ...string) ([]byte, error) {
	flags := []string{"--no-pager", "--no-replace-objects", "--literal-pathspecs"}
	cmd := exec.CommandContext(ctx, "git", append(flags, args...)...) //nolint:gosec // Git reads local objects, with revision options terminated and paths literal.
	cmd.Dir = r.Dir
	cmd.Env = append(cmd.Environ(), "NO_COLOR=1", "GIT_NO_LAZY_FETCH=1")
	return cmd.Output()
}
