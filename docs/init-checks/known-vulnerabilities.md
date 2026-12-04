# Vulnerability check

- Start: `init/project/vulncheck.go`, its pin, its runner and its registration.
- Test: `go test ./features -run TestInitGoVulnerabilityCheck` (`features/init_vulncheck_test.go`)
  over the binary against a fixture database and module proxy.

## Vulnerability check

A project with a `go.mod` also gets a vulnerability check (decision 22), whatever roles it declares. Init
writes a `govulncheck` runner in `.reviewdog.yml`, so `mise run lint` reports each known vulnerability the
code reaches, at the call that reaches it, like the other findings. The runner's command line is
`govulncheck ./...`, and Reviewdog reads govulncheck's own report:

```text
      #1: main.go:5:29: app.main calls vuln.Parse
```

[govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) exits 3 when it finds a vulnerability,
which is a finding and not a failure, so the runner accepts that exit and any other fails the task. Init sets
no toolchain: Go's default `GOTOOLCHAIN=auto` switches up to the `toolchain` line of `go.mod` when the
local Go is older, and a newer local Go is used as it is.

govulncheck has no release binaries, so mise builds it from its module with the `go` backend. It is pinned in
`mise.toml` and `mise.lock` to an exact version. Go's checksum database verifies the modules that backend
builds with, so init adds no check of the installed binary. A project without a `go.mod` gets none of this.
The scan reads the vulnerability database over the network, so it needs `vuln.go.dev`. Run it at push time by
Git's own configuration hooks (Git 2.54 or later):
`git config set hook.anti-slop-vulncheck.event pre-push` and
`git config set hook.anti-slop-vulncheck.command 'mise exec -- govulncheck ./...'`.
