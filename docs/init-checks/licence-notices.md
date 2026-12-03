# Licence notices

- Start: `init/project/notices.go`, its pin, its task and its registration.
- Test: `go test ./features -run TestInitGoLicenceNotices` (`features/init_notices_test.go`)
  over the binary against a file module proxy and the pinned go-licenses.

## Licence notices

A project with a `go.mod` also gets a `notices` task in `mise.toml`, whatever roles it declares. It runs the
pinned [go-licenses](https://github.com/google/go-licenses) directly, with the module path init read from
`go.mod`:

```text
GOROOT=$(go env GOROOT) go-licenses save ./... --save_path third_party/licenses --force --ignore example.invalid/m
```

The task passes the project's own `GOROOT`. go-licenses tells standard-library packages apart by the `GOROOT`
compiled into it, the Go mise built it with, so without this it stops on `Package os does not have module info`
whenever the project runs another Go release.

`mise run notices` saves the licence text, attribution and any source a licence requires of each dependency
to `third_party/licenses`. That folder is the notices: go-licenses keeps the upstream text, and a second run
gives the same folder. Init does not merge it into `THIRD_PARTY_NOTICES.md` or any other file the project
writes, so existing attribution stays as it is, and it writes no script under `.anti-slop/`.

go-licenses has no release binaries, so mise builds it from its module with the `go` backend. It is pinned in
`mise.toml` and `mise.lock` to an exact version, and the checksum go.sum holds for that module is written
beside it. Go's checksum database verifies the module mise builds, so init adds no check of its own. A
`go.mod` whose module path holds a character a module path may not, such as a space or a quote, gets no task,
because the path goes into a shell command. A project without a `go.mod` gets none of this, and init still
succeeds.
