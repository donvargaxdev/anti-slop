package features

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	newScript        = "tools/bin/new-check"
	newMain          = "tools/new-command/main.go"
	oldScript        = "tools/bin/old-check"
	oldMain          = "tools/old-command/main.go"
	executableScript = "#!/bin/sh\nexit 0\n"
	mainSource       = "package main\n\nfunc main() {}\n"
	upstreamDecision = "# Use a local check\n\n## Upstream tools considered\n\n- ShellCheck\n- Semgrep\n\n## Why they do not fit\n\nShellCheck analyzes shell syntax. Semgrep cannot compare the decision records with the tree additions.\n"
)

func TestNewToolWithoutDecision(t *testing.T) {
	repo := toolRepository(t)
	addNewTools(t, repo)
	writeToolFixture(t, repo.dir, "docs/decisions/empty.md", "# No decision\n\n## Upstream tools considered\n- Semgrep\n\n## Why they do not fit\n-\n", 0o600)
	writeToolFixture(t, repo.dir, "docs/decisions/example.md", "```markdown\n"+upstreamDecision+"```\n", 0o600)
	writeToolFixture(t, repo.dir, "docs/decisions/comment.md", "<!--\n"+upstreamDecision+"-->\n", 0o600)
	indentedDecision := strings.ReplaceAll(strings.TrimSpace(upstreamDecision), "\n", "\n    ")
	listExample := "- Example only:\n\n    ```markdown\n    " + indentedDecision + "\n    ```\n"
	writeToolFixture(t, repo.dir, "docs/decisions/list-example.md", listExample, 0o600)
	writeToolFixture(t, repo.dir, "docs/decisions-archive/record.md", upstreamDecision, 0o600)
	commitToolFixture(t, repo, "add tools and incomplete decision")
	assertNewToolFindings(t, runNewTools(t, repo))
	var result struct {
		Schema   int
		OK       bool
		Findings []struct{ File, Rule string }
	}
	if err := json.Unmarshal([]byte(runNewTools(t, repo, "--json")), &result); err != nil {
		t.Fatal(err)
	}
	if result.Schema != 1 || !result.OK || len(result.Findings) != 2 {
		t.Fatalf("expected a successful JSON report with two findings, got %+v", result)
	}
	for i, path := range []string{newScript, newMain} {
		if f := result.Findings[i]; f.File != path || f.Rule != "new-tools" {
			t.Errorf("finding %d = %+v, want new-tools finding for %s", i, f, path)
		}
	}
}

func TestNewToolWithDecision(t *testing.T) {
	for _, test := range []struct {
		name  string
		dir   string
		flags []string
	}{
		{name: "default", dir: "docs/decisions"},
		{name: "configured", dir: "architecture/records", flags: []string{"--decisions-dir", "architecture/records/"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := toolRepository(t)
			addNewTools(t, repo)
			writeToolFixture(t, repo.dir, test.dir+"/consider-tools.md", upstreamDecision, 0o600)
			commitToolFixture(t, repo, "add tools and decision")
			if out := runNewTools(t, repo, test.flags...); out != "" {
				t.Errorf("expected the decision to clear all findings, got %q", out)
			}
		})
	}
}

func TestNewToolDecisionInlineCode(t *testing.T) {
	const candidates = "## Upstream tools considered\n\n"
	const rationale = "\n\n## Why they do not fit\n\nSemgrep cannot compare committed trees.\n"
	for _, tc := range []struct {
		name       string
		record     string
		wantReport bool
	}{
		{name: "literal comment opener", record: candidates + "Semgrep can match the `<!--` marker." + rationale},
		{name: "nested backticks", record: candidates + "Semgrep can match `` `<!-- `` markers." + rationale},
		{name: "escaped backslash", record: candidates + "Semgrep can match < and \\\\`<!--` markers." + rationale},
		{name: "literal before real comment", record: candidates + "Semgrep can match `<!--`.\n<!--" + rationale + "-->\n", wantReport: true},
		{name: "unmatched delimiter", record: candidates + "Semgrep ` <!-- ``" + rationale + "-->\n", wantReport: true},
		{name: "escaped delimiter", record: candidates + "Semgrep \\` <!-- `" + rationale + "-->\n", wantReport: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := toolRepository(t)
			addNewTools(t, repo)
			writeToolFixture(t, repo.dir, "docs/decisions/inline-code.md", tc.record, 0o600)
			commitToolFixture(t, repo, "add tools and decision discussing Markdown")
			out := runNewTools(t, repo)
			if tc.wantReport {
				assertNewToolFindings(t, out)
			} else if out != "" {
				t.Errorf("expected the decision with inline code to clear all findings, got %q", out)
			}
		})
	}
}

func TestNewToolDecisionClosingHashes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		closing    string
		wantReport bool
	}{
		{name: "separated hashes", closing: " \t### \t"},
		{name: "attached hashes", closing: "###", wantReport: true},
		{name: "text after hashes", closing: " ## trailing text", wantReport: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := toolRepository(t)
			addNewTools(t, repo)
			record := "## Upstream tools considered" + tc.closing + "\n\n- ShellCheck\n\n" +
				"## Why they do not fit" + tc.closing + "\n\nShellCheck only analyzes shell syntax.\n"
			writeToolFixture(t, repo.dir, "docs/decisions/closing-hashes.md", record, 0o600)
			commitToolFixture(t, repo, "add tools and decision with closing hashes")
			out := runNewTools(t, repo)
			if tc.wantReport {
				assertNewToolFindings(t, out)
			} else if out != "" {
				t.Errorf("expected the decision with closing hashes to clear all findings, got %q", out)
			}
		})
	}
}

func TestNewToolDecisionOpeningHashes(t *testing.T) {
	const candidates = "## Upstream tools considered\n- ShellCheck\n\n"
	const rationale = "## Why they do not fit\n\n"
	const reason = "ShellCheck cannot compare committed trees.\n"
	for _, tc := range []struct {
		name       string
		record     string
		wantReport bool
	}{
		{name: "shebang prose", record: candidates + rationale + "#!/bin/sh scripts need commit comparison unavailable in ShellCheck.\n"},
		{name: "seven hashes in prose", record: candidates + rationale + "####### " + reason},
		{name: "attached title", record: candidates + "##Why they do not fit\n" + reason, wantReport: true},
		{name: "comment is not a separator", record: candidates + "##<!-- note -->Why they do not fit\n" + reason, wantReport: true},
		{name: "seven hashes in title", record: candidates + "####### Why they do not fit\n" + reason, wantReport: true},
		{name: "nonbreaking space in title", record: candidates + "##\u00a0Why they do not fit\n" + reason, wantReport: true},
		{name: "six hashes and a tab", record: candidates + "######\tWhy they do not fit\n" + reason},
		{name: "empty heading closes the section", record: candidates + rationale + "##\n" + reason, wantReport: true},
		{name: "hash prose starts a wrapped code span", record: candidates + rationale + "#!/bin/sh matches `<!--\nmarkers`.\n"},
		{name: "hash prose ends a wrapped code span", record: "## Upstream tools considered\nShellCheck matches `<!--\n#marker`.\n\n" + rationale + reason},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := toolRepository(t)
			addNewTools(t, repo)
			writeToolFixture(t, repo.dir, "docs/decisions/opening-hashes.md", tc.record, 0o600)
			commitToolFixture(t, repo, "add tools and decision with hash-prefixed lines")
			out := runNewTools(t, repo)
			if tc.wantReport {
				assertNewToolFindings(t, out)
			} else if out != "" {
				t.Errorf("expected the decision to clear all findings, got %q", out)
			}
		})
	}
}

func TestNewToolDecisionListFence(t *testing.T) {
	const fence = "```"
	example := strings.ReplaceAll(strings.TrimSpace(upstreamDecision), "\n", "\n  ")
	repo := toolRepository(t)
	addNewTools(t, repo)
	writeToolFixture(t, repo.dir, "docs/decisions/list-fence.md", "- "+fence+"markdown\n  "+example+"\n  "+fence+"\n", 0o600)
	commitToolFixture(t, repo, "add tools and only a list-nested example")
	assertNewToolFindings(t, runNewTools(t, repo))
}

func TestNewToolDecisionMultilineCodeSpan(t *testing.T) {
	repo := toolRepository(t)
	addNewTools(t, repo)
	record := "## Upstream tools considered\n\nSemgrep matches `<!--\nmarkers`.\n\n" +
		"## Why they do not fit\n\nSemgrep cannot compare committed trees.\n"
	writeToolFixture(t, repo.dir, "docs/decisions/multiline-inline-code.md", record, 0o600)
	commitToolFixture(t, repo, "add tools and decision with a wrapped code span")
	if out := runNewTools(t, repo); out != "" {
		t.Errorf("expected multiline inline code to preserve the rationale, got %q", out)
	}
}

func TestNewToolDecisionSubsections(t *testing.T) {
	const candidates = "## Upstream tools considered\n"
	const rationale = "## Why they do not fit\n"
	for _, tc := range []struct {
		name       string
		record     string
		wantReport bool
	}{
		{name: "nested discussion", record: candidates + "### Semgrep\n- Semgrep matches source patterns.\n\n" +
			rationale + "### Repository checks\n#### Committed trees\nSemgrep cannot compare committed trees.\n"},
		{name: "headings without discussion", record: candidates + "### Semgrep\n\n" +
			rationale + "### Semgrep cannot compare trees\n", wantReport: true},
		{name: "same level ends section", record: candidates + "## Related work\n### Semgrep\nSemgrep matches source patterns.\n\n" +
			rationale + "Semgrep cannot compare committed trees.\n", wantReport: true},
		{name: "shallower level ends section", record: candidates + "- Semgrep\n\n" + rationale +
			"# Follow-up\n### Repository checks\nSemgrep cannot compare committed trees.\n", wantReport: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := toolRepository(t)
			addNewTools(t, repo)
			writeToolFixture(t, repo.dir, "docs/decisions/subsections.md", tc.record, 0o600)
			commitToolFixture(t, repo, "add tools and decision with subsections")
			out := runNewTools(t, repo)
			if tc.wantReport {
				assertNewToolFindings(t, out)
			} else if out != "" {
				t.Errorf("expected subsection content to clear all findings, got %q", out)
			}
		})
	}
}

func TestNewToolDecisionSetextHeadings(t *testing.T) {
	const candidates = "## Upstream tools considered\n- ShellCheck\n\n"
	const rationale = "## Why they do not fit\n"
	const reason = "ShellCheck only analyzes shell syntax.\n"
	for _, tc := range []struct {
		name       string
		record     string
		wantReport bool
	}{
		{name: "required headings", record: "Upstream tools considered\n---\n- ShellCheck\n\n" +
			"Why they do not fit\n===\n" + reason},
		{name: "same level closes the section", record: candidates + rationale +
			"\nReferences\n---\nShellCheck documentation.\n", wantReport: true},
		{name: "shallower wrapped heading closes the section", record: candidates + rationale +
			"\nReferences and\nfurther reading\n===\nShellCheck documentation.\n", wantReport: true},
		{name: "deeper heading keeps the section", record: candidates + "Why they do not fit\n===\n\n" +
			"ShellCheck limitations\n---\n" + reason},
		{name: "thematic break keeps the section", record: candidates + rationale + "\n---\n" + reason},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := toolRepository(t)
			addNewTools(t, repo)
			writeToolFixture(t, repo.dir, "docs/decisions/setext.md", tc.record, 0o600)
			commitToolFixture(t, repo, "add tools and decision with Setext headings")
			out := runNewTools(t, repo)
			if tc.wantReport {
				assertNewToolFindings(t, out)
			} else if out != "" {
				t.Errorf("expected the decision with Setext headings to clear all findings, got %q", out)
			}
		})
	}
}

func TestExistingToolUnreported(t *testing.T) {
	repo := toolRepository(t)
	writeToolFixture(t, repo.dir, "README.md", "An unrelated change.\n", 0o600)
	commitToolFixture(t, repo, "edit readme")
	if out := runNewTools(t, repo); out != "" {
		t.Errorf("expected no findings for programs in the base, got %q", out)
	}
	writeToolFixture(t, repo.dir, oldScript, "#!/bin/sh\nexit 1\n", 0o700)
	writeToolFixture(t, repo.dir, "tools/old-command/helper.go", "package main\n", 0o600)
	commitToolFixture(t, repo, "change existing tools")
	if out := runNewTools(t, repo); out != "" {
		t.Errorf("expected no findings for changes to existing programs, got %q", out)
	}
}

func TestCheckReportsOnlyNewPrograms(t *testing.T) {
	repo := toolRepository(t)
	addNewTools(t, repo)
	writeToolFixture(t, repo.dir, "tools/bin/data", "plain data\n", 0o700)
	toolFixtureGit(t, repo, "rm", "--quiet", "--", oldScript)
	commitToolFixture(t, repo, "add and remove programs")
	writeToolFixture(t, repo.dir, oldScript, executableScript, 0o700)
	writeToolFixture(t, repo.dir, "tools/uncommitted/main.go", mainSource, 0o600)
	assertNewToolFindings(t, runNewTools(t, repo))
}

func TestCheckWithDecisionAndUnavailableBase(t *testing.T) {
	repo := toolRepository(t)
	addNewTools(t, repo)
	record := strings.ReplaceAll(upstreamDecision, "\n", "\r\n")
	writeToolFixture(t, repo.dir, "records/new.md", record, 0o600)
	commitToolFixture(t, repo, "add programs and a decision")
	if out := runNewTools(t, repo, "--decisions-dir", "records"); out != "" {
		t.Errorf("expected the CRLF decision to clear all findings, got %q", out)
	}

	result, err := repo.Run(Run{Args: []string{"new-tools", "--base", "missing", "--decisions-dir", "records", "--json"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Exit != 82 || result.Stderr != "" {
		t.Fatalf("expected exit 82 with a JSON diagnostic, got %+v", result)
	}
	var response struct {
		OK       bool
		Problems []struct{ Rule string }
	}
	if err := json.Unmarshal([]byte(result.Stdout), &response); err != nil {
		t.Fatal(err)
	}
	if response.OK || len(response.Problems) != 1 || response.Problems[0].Rule != "new-tools.git-unavailable" {
		t.Errorf("expected an unavailable Git base diagnostic, got %s", result.Stdout)
	}
}

func TestNewToolDecisionFromSubdirectory(t *testing.T) {
	repo := toolRepository(t)
	addNewTools(t, repo)
	writeToolFixture(t, repo.dir, "records/new.md", upstreamDecision, 0o600)
	commitToolFixture(t, repo, "add programs and a decision")
	repo.dir = filepath.Join(repo.dir, "tools", "new-command")
	if out := runNewTools(t, repo, "--decisions-dir", "records"); out != "" {
		t.Errorf("expected the configured decision to clear findings from a nested working directory, got %q", out)
	}
	assertNewToolFindings(t, runNewTools(t, repo, "--decisions-dir", "another/directory"))
}

func TestNewToolRejectsInvalidInputs(t *testing.T) {
	repo := toolRepository(t)
	for _, tc := range []struct {
		flag  string
		value string
	}{
		{flag: "--base", value: "bad\nrevision"},
		{flag: "--decisions-dir", value: "."},
		{flag: "--decisions-dir", value: "../records"},
		{flag: "--decisions-dir", value: "docs\\decisions"},
		{flag: "--decisions-dir", value: "docs/records\n"},
	} {
		args := []string{"new-tools", "--json"}
		if tc.flag != "--base" {
			args = append(args, "--base", "base")
		}
		result, err := repo.Run(Run{Args: append(args, tc.flag, tc.value)})
		if err != nil {
			t.Fatal(err)
		}
		if result.Exit != 80 || result.Stderr != "" || !strings.Contains(result.Stdout, tc.flag+" must") {
			t.Errorf("expected exit 80 and a JSON diagnostic for %s %q, got %+v", tc.flag, tc.value, result)
		}
	}
}

func assertNewToolFindings(t *testing.T, out string) {
	t.Helper()
	if strings.Count(out, "\n") != 2 ||
		!strings.Contains(out, newScript+": new-tools:") || !strings.Contains(out, newMain+": new-tools:") {
		t.Errorf("expected findings only for %s and %s, got %q", newScript, newMain, out)
	}
}

func addNewTools(t *testing.T, repo *binary) {
	t.Helper()
	writeToolFixture(t, repo.dir, newScript, executableScript, 0o700)
	writeToolFixture(t, repo.dir, newMain, mainSource, 0o600)
	writeToolFixture(t, repo.dir, "tools/new-command/support.go", "package main\n", 0o600)
	writeToolFixture(t, repo.dir, "tools/examples/demo", executableScript, 0o600)
	writeToolFixture(t, repo.dir, "tools/library/helper.go", "package library\n", 0o600)
	writeToolFixture(t, repo.dir, "tools/library/example_test.go", "package main\n", 0o600)
	writeToolFixture(t, repo.dir, "tools/library/_ignored.go", "package main\n", 0o600)
	writeToolFixture(t, repo.dir, "scripts/check", executableScript, 0o700)
}

func toolRepository(t *testing.T) *binary {
	t.Helper()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := build(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := &binary{bin: bin, dir: t.TempDir()}
	toolFixtureGit(t, repo, "init", "--quiet")
	writeToolFixture(t, repo.dir, "README.md", "Base\n", 0o600)
	writeToolFixture(t, repo.dir, oldScript, executableScript, 0o700)
	writeToolFixture(t, repo.dir, oldMain, mainSource, 0o600)
	writeToolFixture(t, repo.dir, "docs/decisions/existing.md", upstreamDecision, 0o600)
	commitToolFixture(t, repo, "base")
	toolFixtureGit(t, repo, "tag", "base")
	return repo
}

func commitToolFixture(t *testing.T, repo *binary, message string) {
	t.Helper()
	toolFixtureGit(t, repo, "add", "--", ".")
	for _, name := range []string{newScript, oldScript, "scripts/check", "tools/bin/data"} {
		if _, err := os.Stat(filepath.Join(repo.dir, filepath.FromSlash(name))); err == nil {
			toolFixtureGit(t, repo, "update-index", "--chmod=+x", "--", name)
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	toolFixtureGit(t, repo, "commit", "--quiet", "-m", message)
}

func writeToolFixture(t *testing.T, root, name, data string, mode os.FileMode) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}

func toolFixtureGit(t *testing.T, repo *binary, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = repo.dir
	cmd.Env = repo.env()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func runNewTools(t *testing.T, repo *binary, flags ...string) string {
	t.Helper()
	result, err := repo.Run(Run{Args: append([]string{"new-tools", "--base", "base"}, flags...)})
	if err != nil {
		t.Fatal(err)
	}
	if result.Exit != 0 || result.Stderr != "" {
		t.Fatalf("expected a report-only run, got exit %d, stdout %q, stderr %q", result.Exit, result.Stdout, result.Stderr)
	}
	return result.Stdout
}
