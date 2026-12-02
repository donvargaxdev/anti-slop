# Go licence notices are saved by a pinned go-licenses between markers

Issue [#35](https://github.com/donvargaxdev/anti-slop/issues/35), part of
[#29](https://github.com/donvargaxdev/anti-slop/issues/29), asks `anti-slop init` to generate the
go-licenses invocation and configuration for a Go module. Init writes the native invocation of an upstream
tool and finds no licence of its own.

Init plugs the notices in only for a project with a `go.mod`; without one it writes none of it and still
succeeds. It detects the language and the module and takes no role: the notices do not depend on the roles
of decision 19, so they are the same before and after a role is declared.

The command is `.anti-slop/notices.sh`, run as the `notices` task of the generated `mise.toml`. It runs
`go-licenses save ./... --ignore <module>` into a folder under `.anti-slop/`, which has the licence and
notice files of each dependency under its module path. The script reads the module path from `go.mod` when
it runs, so one script serves every project. It writes those files, verbatim and in sorted order, between
two marker lines of `THIRD_PARTY_NOTICES.md`. The text outside the markers is the project's and is never
touched: a file with attribution already in it keeps all of it, and a file without markers gets the block
after its last line. Writing the block twice gives the same file. A file with one marker, or the markers in
the wrong order, is refused unchanged. `NOTICES_FILE` names another file.

`go-licenses save` and not `report`: `report` asks the network for a URL of each licence and the notices
need none. The module itself is left out with `--ignore`, so its own licence is not listed as a
dependency's.

go-licenses publishes no release binaries, so mise builds it from its module with the `go` backend, pinned in
`mise.toml` and `mise.lock` to an exact version. That backend's lock holds no archive checksum, so the checksum
go.sum holds for the module (`h1:`) is written beside the pin and enforced by the script, which reads the
build information of the installed binary and refuses one that is not the pinned module at that sum. The
checksum is the hash of the module's files at the `v2.0.1` tag of the upstream repository.

The black-box test serves the dependency from a module proxy of files. It uses the pinned go-licenses when
the PATH has it. A machine without it gets a stand-in, a small program built from the same proxy under the
module's path and version, that does the one thing the script uses: copy the licence files of each dependency.
The stand-in names a checksum of its own, so the test runs a copy of the script with that checksum in the pin's
place, and the refusal of a tool that is not the pinned one is tested on the script as generated.

Hooks are Git's own configuration hooks (Git 2.54 and later), which the project sets. Init writes none:
`git config set hook.anti-slop-notices.event pre-push` with the command `mise run notices`.

## Upstream tools considered

- [go-licenses](https://github.com/google/go-licenses) finds and classifies the licences of a Go module's
  dependencies and saves the files their terms require. It is the only added tool.
- [golangci-lint](https://golangci-lint.run) and [Staticcheck](https://staticcheck.dev) judge source and
  have no check of dependencies' licences.
- [Trivy](https://trivy.dev) and [ORT](https://oss-review-toolkit.org) scan licences across ecosystems and are
  larger than a Go module needs.

## Why they do not fit

go-licenses alone writes the files a Go dependency's licence requires to be kept with a distribution. It
writes a folder of files and no single document, so init writes the script that joins them without changing
what the project has written beside them.
