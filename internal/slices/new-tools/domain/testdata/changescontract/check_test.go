package changescontract

import (
	"context"
	"slices"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/domain"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port/porttest"
)

func TestCheckDecision(t *testing.T) {
	const headings = "## Upstream tools considered\n- ShellCheck\n\n## Why they do not fit\nShellCheck only analyzes shell syntax.\n"
	const candidates = "## Upstream tools considered\n- ShellCheck\n"
	const why = "## Why they do not fit\n"
	for _, tc := range []struct {
		name    string
		record  string
		cleared bool
	}{
		{name: "record", record: headings, cleared: true},
		{name: "backtick example", record: "```markdown\n" + headings + "```\n"},
		{name: "tilde example", record: "   ~~~markdown\n" + headings + "   ~~~\n"},
		{name: "fenced rationale", record: candidates + why + "```\nOnly sample text here.\n```\n"},
		{name: "indented example", record: "- Example only:\n\n    ```markdown\n    ## Upstream tools considered\n    - ShellCheck\n    ## Why they do not fit\n    Example rationale.\n    ```\n"},
		{name: "tab indented rationale", record: candidates + why + "\n\tExample rationale.\n"},
		{name: "shorter marker", record: "````\n```\n" + headings + "````\n"},
		{name: "different marker", record: "~~~\n```\n" + headings + "~~~\n"},
		{name: "closing marker with info", record: "~~~\n~~~markdown\n" + headings + "~~~\n"},
		{name: "unclosed example", record: "```\n" + headings},
		{name: "too few markers", record: "``\n" + headings, cleared: true},
		{name: "indented sample", record: "    ```\n\n" + headings, cleared: true},
		{name: "backtick in info string", record: "```inline`code\n" + headings, cleared: true},
		{name: "longer closing marker", record: "~~~\nExample only.\n~~~~  \n" + headings, cleared: true},
		{name: "rationale after example", record: candidates + why + "```\nExample only.\n```\nShell only.\n", cleared: true},
		{name: "commented record", record: "<!--\n" + headings + "-->\n"},
		{name: "commented rationale", record: candidates + why + "- <!-- Shell only. -->\n"},
		{name: "unclosed comment", record: "<!--\n" + headings},
		{name: "comment after heading", record: candidates + "## Why they do not fit <!-- note -->\nShell only.\n", cleared: true},
		{name: "text after comment", record: candidates + why + "<!-- note\n    -->Shell only. <!-- note -->\n", cleared: true},
		{name: "fence inside comment", record: "<!--\n```\n-->\n" + headings, cleared: true},
		{name: "comment inside fence", record: "```\n<!--\n```\n" + headings, cleared: true},
		{name: "comment opener in code rationale", record: candidates + why + "`` `<!-- Semgrep cannot compare trees. ``\n", cleared: true},
		{name: "comment after escaped backtick", record: candidates + why + "\\` <!-- Shell only. --> `\n"},
		{name: "comment after unmatched backtick", record: candidates + why + "` <!-- Shell only. --> ``\n"},
		{name: "list fence", record: "- ```markdown\n  ## Upstream tools considered\n  - ShellCheck\n  ## Why they do not fit\n  Example rationale.\n  ```\n"},
		{name: "ordered list fence", record: "1. ~~~markdown\n   ## Upstream tools considered\n   - ShellCheck\n   ## Why they do not fit\n   Example rationale.\n   ~~~\n"},
		{name: "decision after list fence", record: "- ```md\n  Example.\n  ```\n\n" + headings, cleared: true},
		{name: "decision inside list after fence closes", record: "- ```md\n  Example.\n  ```\n  ## Upstream tools considered\n  - ShellCheck\n  ## Why they do not fit\n  Shell only.\n", cleared: true},
		{name: "decision after unclosed list fence", record: "- ```md\n  Example.\n\n" + headings, cleared: true},
		{name: "indented list fence with an outdented record", record: " - ```md\n   Example.\n\n  ## Upstream tools considered\n  - ShellCheck\n  ## Why they do not fit\n  Shell only.\n", cleared: true},
		{name: "list fence with an unindented blank line", record: "- ```md\n\n  ## Upstream tools considered\n  - ShellCheck\n  ## Why they do not fit\n  Example rationale.\n  ```\n"},
		{name: "overindented list fence closer", record: "- ```md\n      ```\n  ## Upstream tools considered\n  - ShellCheck\n  ## Why they do not fit\n  Example rationale.\n  ```\n"},
		{name: "ordered marker requires digits", record: candidates + why + "v. ~~~markdown\n", cleared: true},
		{name: "multiline code span", record: candidates + "Semgrep matches ``<!--\n` markers\nacross lines``.\n" + why + "Shell only.\n", cleared: true},
		{name: "code span cannot cross a blank line", record: candidates + "Semgrep `<!--\n\nmarkers`.\n" + why + "Example only.\n-->\n"},
		{name: "code span cannot cross a heading", record: candidates + "Semgrep `<!--\n" + why + "Example only. `\n-->\n"},
		{name: "code span cannot cross a fence", record: candidates + "Semgrep `<!--\n~~~\nmarkers`.\n" + why + "Example only.\n-->\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			head := []port.File{
				scriptFile,
				{Path: "docs/decisions/new.md", Content: []byte(tc.record)},
			}
			var want []string
			if !tc.cleared {
				want = []string{scriptFile.Path}
			}
			assertFindings(t, porttest.Changes{Base: base, Head: head}, "docs/decisions", want)
		})
	}
}

func TestCheckDecisionEscapedCommentOpener(t *testing.T) {
	const candidates = "## Upstream tools considered\n"
	const rationale = "\n\n## Why they do not fit\nShellCheck cannot compare Git trees.\n"
	for _, tc := range []struct {
		name       string
		text       string
		wantReport bool
	}{
		{name: "escaped opener", text: `ShellCheck can match \<!-- markers.`},
		{name: "escaped backslash before comment", text: `ShellCheck can match \\<!-- markers.`, wantReport: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			head := []port.File{
				scriptFile,
				{Path: "docs/decisions/new.md", Content: []byte(candidates + tc.text + rationale)},
			}
			var want []string
			if tc.wantReport {
				want = []string{scriptFile.Path}
			}
			assertFindings(t, porttest.Changes{Base: base, Head: head}, "docs/decisions", want)
		})
	}
}

func TestCheckDecisionSetextUnderlines(t *testing.T) {
	const candidates = "Upstream tools considered\n-\n- ShellCheck\n\n"
	const rationale = "Why they do not fit\n=\nShellCheck only analyzes shell syntax.\n"
	for _, tc := range []struct {
		name       string
		record     string
		wantReport bool
	}{
		{name: "single character underlines", record: candidates + rationale},
		{name: "Setext with closing ATX hashes", record: candidates + "## Why they do not fit ##\nShellCheck cannot compare <tree> revisions.\n"},
		{name: "indented underlines with trailing whitespace", record: "Upstream tools considered\r\n   --- \t\r\n- ShellCheck\r\n\r\n" + rationale},
		{name: "mixed marks", record: candidates + "Why they do not fit\n=-=\nShell only.\n", wantReport: true},
		{name: "underline with trailing text", record: candidates + "Why they do not fit\n--- notes\nShell only.\n", wantReport: true},
		{name: "indented code underline", record: candidates + "Why they do not fit\n    ---\nShell only.\n", wantReport: true},
		{name: "commented underline", record: candidates + "Why they do not fit\n<!--\n---\n-->\nShell only.\n", wantReport: true},
		{name: "fenced decision", record: "```markdown\n" + candidates + rationale + "```\n", wantReport: true},
		{name: "fence separates heading from underline", record: candidates + "Why they do not fit\n```\nExample.\n```\n---\nShell only.\n", wantReport: true},
		{name: "body before a fence counts", record: candidates + rationale + "```\nExample.\n```\n"},
		{name: "thematic break after list item", record: "## Upstream tools considered\n- ShellCheck\n---\n" + rationale},
		{name: "inline code stops at underline", record: candidates + "## Why they do not fit\n\nReferences `\n---\nSee `ShellCheck` docs.\n", wantReport: true},
		{name: "indented marks inside inline code", record: "## Upstream tools considered\nShellCheck `<!--\n    ---\nexample`.\n\n" + rationale},
	} {
		t.Run(tc.name, func(t *testing.T) {
			head := []port.File{scriptFile, {Path: "docs/decisions/new.md", Content: []byte(tc.record)}}
			var want []string
			if tc.wantReport {
				want = []string{scriptFile.Path}
			}
			assertFindings(t, porttest.Changes{Base: base, Head: head}, "docs/decisions", want)
		})
	}
}

func TestCheckPropagatesReadFailure(t *testing.T) {
	findings, failure := domain.Check(t.Context(), porttest.Changes{}, base, "docs/decisions")
	if _, ok := failure.(*port.Unavailable); !ok || findings != nil {
		t.Errorf("Check with an unavailable base = %v, %T; want no findings and Unavailable", findings, failure)
	}
}

type cancellingChanges struct {
	porttest.Changes
	cancel context.CancelFunc
}

func (c cancellingChanges) Read(ctx context.Context, revision, decisionsDir string) (port.Snapshot, port.Failure) {
	snapshot, failure := c.Changes.Read(ctx, revision, decisionsDir)
	c.cancel()
	return snapshot, failure
}

func TestCheckStopsAfterRead(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	changes := cancellingChanges{
		Changes: porttest.Changes{Base: base, Head: []port.File{scriptFile}},
		cancel:  cancel,
	}
	findings, failure := domain.Check(ctx, changes, base, "docs/decisions")
	if _, ok := failure.(*port.Cancelled); !ok || findings != nil {
		t.Errorf("Check after cancellation = %v, %T; want no findings and Cancelled", findings, failure)
	}
}

func assertFindings(t *testing.T, changes port.Changes, decisionsDir string, want []string) {
	t.Helper()
	findings, failure := domain.Check(t.Context(), changes, base, decisionsDir)
	if failure != nil || !slices.Equal(findings, want) {
		t.Errorf("Check = %v, %T; want %v with no failure", findings, failure, want)
	}
}
