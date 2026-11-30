# New tool decisions are checked against committed Git trees

Issue [#30](https://github.com/donvargaxdev/anti-slop/issues/30) asks for a report
when a change introduces a local program without recording the upstream tools
considered. The check needs the path, mode and contents of files in a Git change,
including Markdown and scripts as well as Go. A Go analyzer works on packages
and has no commit comparison or executable mode.

Compare a caller-selected base commit and `HEAD` with Git plumbing. Read the
committed file mode to recognize executable scripts on all platforms. Read the
Go package clause with the standard Go parser, which needs no compilation or
dependency loading. A qualifying Markdown addition needs text under both named
headings so the rule can distinguish an empty template from a record.

## Upstream tools considered

- [golangci-lint's `new-from-rev`](https://github.com/golangci/golangci-lint/blob/main/.golangci.reference.yml)
  scopes existing Go lint findings to a Git diff.
- [Revive's `package-naming`](https://github.com/revive-lint/revive/blob/master/RULES_DESCRIPTIONS.md#package-naming)
  checks Go package names.
- [Go Critic's `whyNoLint`](https://github.com/go-critic/go-critic/blob/master/docs/overview.md#whynolint)
  requires an explanation for a Go source suppression.
- [Staticcheck's SA3000](https://github.com/dominikh/go-tools/tree/master/staticcheck/sa3000)
  checks exit handling in Go's `TestMain`.
- [Semgrep's generic mode](https://github.com/semgrep/semgrep-docs/blob/main/docs/writing-rules/generic-pattern-matching.mdx)
  matches text patterns in a file.
- [Landmines' `no-github-scripts`](https://github.com/interfere-inc/landmines#workflow)
  restricts TypeScript, shell and Python scripts under `.github/`.

## Why they do not fit

The Go checks cover source and lint findings. Semgrep can match the package
clause or the headings, but its file-pattern rules do not combine committed Git
modes, path additions and records in the same change. Landmines checks an
entirely different directory and policy. The rule fills the gap with Git and
the Go standard library.
