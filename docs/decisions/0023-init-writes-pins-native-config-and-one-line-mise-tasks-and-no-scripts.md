# Init writes pins, native configuration and one-line mise tasks, and no scripts

Issue [#46](https://github.com/donvargaxdev/anti-slop/issues/46), part of
[#29](https://github.com/donvargaxdev/anti-slop/issues/29). Decisions 21 and 22 each shipped a shell
script that init copied into every project, `.anti-slop/coverage.sh` and `.anti-slop/govulncheck.sh`.
This decision replaces what they wrote for coverage and for the checks around govulncheck; the rest of
both stays. Init detects the language, the module path and the tool configuration it finds, and merges with
existing settings. These tasks plug in only for a project with a `go.mod`.

**govulncheck** runs as it is: the runner is `govulncheck ./...`, and Reviewdog reads govulncheck's own
report. Exit 3 is govulncheck's way to say it found something, so the runner accepts it and any other
failure fails the task. Go's default `GOTOOLCHAIN=auto` already switches up to the `toolchain` line of
`go.mod` when the local Go is older, so init sets nothing for it. A newer local Go is used as it is, which is
accepted. The scan covers the packages and not their tests, and it prints no toolchain line.

**Checksum checks** go. Go's checksum database already verifies the modules mise builds with its `go`
backend, so init adds no check of the installed binary, and the pin carries no `h1:` sum beside it.

**Coverage** was report-only while itos-cc had no floors command: the task was `go test -cover ./...`. itos-cc
0.60.0 ships per-package floors as a command (donvargax/itos-cc#92), so the task is now the one line
`itos-cc coverage floors`, with the pinned `github:donvargax/itos-cc` in `mise.toml` and `mise.lock`, and the
floors of the declared roles and slices are native configuration in `itos-cc.yaml` (issue #76). Measuring, merging
unit and scenario counters and comparing each package with its floor stay in itos-cc. The floor files and the
go-test-coverage pin of decision 21 stay removed. The roles in `anti-slop.yaml` stay, since the import rules and the
floors read them.

## Upstream tools considered

- `go test -cover` reports each package's coverage and needs no pin.
- govulncheck's own text report names the call that reaches a vulnerability, which the Reviewdog error
  format reads.

## Why they do not fit

Nothing is added. A script was the way to hold a floor and to set a toolchain, and both are now the job of a
tool upstream.
