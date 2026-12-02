package project

import "github.com/donvargaxdev/anti-slop/internal/slices/init/port"

// goFormatCommand runs gofmt on the staged Go files, rewriting each and staging
// it again. A file that also has changes not staged is never staged whole: it is
// refused while its staged version is not formatted or gofmt cannot read it. xargs gets no -r, which
// BSD's lacks; the loop does nothing when it is handed no path.
const goFormatCommand = `git diff --cached --name-only -z --diff-filter=ACMR -- '*.go' | xargs -0 sh -c ` +
	`'for f; do if git diff --quiet -- "$f"; then gofmt -w -- "$f" && git add -- "$f" || exit 1; ` +
	`else out=$(git cat-file blob ":0:$f" | gofmt -l 2>&1) || { echo "$f has unstaged changes and gofmt failed on its staged version: $out" >&2; exit 1; }; ` +
	`test -z "$out" || { echo "$f is not gofmt-formatted and has unstaged changes" >&2; exit 1; }; fi; done' sh`

// goVetCommand vets every package of the module before a push.
const goVetCommand = "go vet ./..."

// The Go commands of the Git hooks are the Git hooks check's own: a Go module formats what it
// commits and vets what it pushes. The hooks file and its merge are in hooks.go.
func init() {
	register(check{name: "git-hooks", doc: "git-hooks.md", plan: func(stacks port.Stacks) *contribution {
		if !stacks.GoModule {
			return nil
		}
		return &contribution{
			preCommit: []hookCommand{{hookRewrite, goFormatCommand}},
			prePush:   []hookCommand{{hookInspect, goVetCommand}},
		}
	}})
}
