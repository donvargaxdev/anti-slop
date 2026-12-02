# Known vulnerabilities are found by a pinned govulncheck run with the module's own toolchain

Partly superseded by decision 23: init no longer writes the script this record describes.

Issue [#34](https://github.com/donvargaxdev/anti-slop/issues/34), part of
[#29](https://github.com/donvargaxdev/anti-slop/issues/29), asks `anti-slop init` to configure
govulncheck for a Go module. Init writes native configuration of an upstream tool and no
check of its own.

Init plugs the check in only for a project with a `go.mod`; without one it writes none of it and
still succeeds. It detects the language and the module and takes no role: the check does not depend on
the roles of decision 19, so it is the same before and after a role is declared.

The check is `.anti-slop/govulncheck.sh`, a runner of the generated `.reviewdog.yml` that the lint task
runs. It reads `GOTOOLCHAIN` from the `toolchain` directive of `go.mod` for the one invocation, so the
standard library it judges is the one the module ships; without a directive it uses the Go on the PATH,
and a directive that is not a Go toolchain name is refused before it reaches the environment. It runs
govulncheck at its default symbol level over every package and its tests, so only a vulnerability the code
reaches is reported, and it prints each at the call that reaches it, as `file:line:column: advisory
summary (call; found in, fixed in)`, which is the line Reviewdog filters against the changed lines. It
prints the toolchain govulncheck says it ran with on stderr. A finding is not a failure, as for every other
runner, and a scan that could not run, such as one whose toolchain cannot be had, fails the task. The
script reads govulncheck's text report, which the pinned version fixes; SARIF puts every finding at
`go.mod:1` and so would report none on a changed line.

govulncheck publishes no release binaries, so mise builds it from its module with the `go` backend, pinned
in `mise.toml` and `mise.lock` to an exact version. That backend's lock holds no archive checksum, so the
checksum go.sum holds for the module (`h1:`) is written beside the pin and enforced by the script, which reads
the build information of the installed binary and refuses one that is not the pinned module at that sum.
`GOVULNDB` names another database, and the black-box test uses a folder of files for the database
and for the module proxy, so it needs no network.

Hooks are Git's own configuration hooks (Git 2.54 and later), which the project sets. Init writes none: the
lint task is the check's hook already, and a push-time hook is
`git config set hook.anti-slop-vulncheck.event pre-push` with the command
`mise exec -- sh .anti-slop/govulncheck.sh`.

## Upstream tools considered

- [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) is the Go team's check for known
  vulnerabilities in the code and the standard library it reaches. It is the only added tool.
- [golangci-lint](https://golangci-lint.run) has no vulnerability database; its gosec rules judge source
  patterns, and not known advisories in dependencies.
- [OSV-Scanner](https://google.github.io/osv-scanner/) and Dependabot match module versions with
  advisories and do not say whether the code calls the vulnerable symbol.

## Why they do not fit

govulncheck alone reads call graphs against the Go vulnerability database, and so reports only the
vulnerabilities a project's code reaches. It needs the module's toolchain set around it, which no
configuration of it holds, so init writes the script that does.
