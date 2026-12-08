# anti-slop

anti-slop is a command line, built from the Go module
`github.com/donvargaxdev/anti-slop` and maintained by donvargaxdev.

## What it does

Pass Go package patterns to an analyzer command, such as `anti-slop comments ./...`.
The analyzers print findings with source locations.

| Command | Reports |
| --- | --- |
| `clockpoll` | Test loops that poll the wall clock |
| `comments` | Go comments that no tool reads |
| `conditions` | Long compound `if` and `for` conditions |
| `funclen` | Go function bodies longer than 70 lines |
| `recursion` | Direct recursion and short call cycles |
| `suppressions` | `//nolint` comments that switch off the import rules |

Scripts that used `anti-slop count` need a replacement for line and word counts.
See the [count migration guide](docs/upgrading/0008-remove-count.md).

The public behaviour lives in [features/](features/README.md) as scenarios, which godog runs
in process against the ports' fakes, and against the binary the harness builds for the platform
it is on where `ANTI_SLOP_FEATURES_BINARY_DRIVER=1` is set. The release machinery a
command line needs, its workflow and its version and notes tools, is here as well.

## Install

```sh
go install github.com/donvargaxdev/anti-slop/cmd/anti-slop@v<version>
```

`@latest` can lag the newest release for a while, since the Go module proxy refreshes its list
of versions on its own schedule; `@v<version>` never does, and the release asks the proxy for
each new version when it publishes. Each release's archives are attested, and
`gh attestation verify <archive> -R donvargaxdev/anti-slop` checks one. Every archive holds
`LICENSE`, `README.md` and `THIRD_PARTY_NOTICES.md`, the notices of the modules the binary links
and of Go.

A release can also publish a container image, built by GoReleaser's `kos` section with no
Dockerfile, on a distroless base pinned by digest, for linux/amd64 and linux/arm64, tagged with the
version alone. It is off. To turn it on, set `disable: false` in `.goreleaser.yaml`'s `kos` section
and push that one commit; the release then pushes `ghcr.io/donvargaxdev/anti-slop:<version>`,
attests its digest and verifies the attestation before it publishes. Pull it by digest and verify
it:

```sh
docker pull ghcr.io/donvargaxdev/anti-slop@sha256:<digest>
gh attestation verify oci://ghcr.io/donvargaxdev/anti-slop@sha256:<digest> -R donvargaxdev/anti-slop
```

The release's run prints the digest, and the image's page on GitHub lists it.

## Check it

```sh
go build ./...
go test ./...
ANTI_SLOP_FEATURES_BINARY_DRIVER=1 go test ./features -count=1
```

Its other gates are formatting, vet, `mise run lint` (golangci-lint, go-arch-lint, govulncheck
and the prose checks), `mise run coverage` (each package held to its floor), `mise run notices`,
`mise run secrets` and a fresh mutation run over the pushed commits; [docs/go.md](docs/go.md)
describes each. `.github/workflows/ci.yml` runs them with the tools `anti-slop init` pinned in
`mise.toml` (`mise install --locked`; [docs/init.md](docs/init.md)).

golangci-lint's `funlen` supports a 70-line function limit and has no setting to exempt case
data in table-driven tests. anti-slop keeps `funclen` to provide that exemption.

## Hooks

The hooks are the two `anti-slop init` writes into [`.anti-slop/hooks.gitconfig`](.anti-slop/hooks.gitconfig),
which Git runs from its own configuration (Git 2.54 or later) with no script. A clone's local
configuration does not read the file until it includes it, and every worktree of the clone shares
what the clone includes. Include it once in each clone, from the top of the working tree:

```sh
git config --local --add include.path "$(pwd)/.anti-slop/hooks.gitconfig"
```

Running `anti-slop init` in the clone adds the same include. `git hook list pre-commit` and
`git hook list pre-push` name what a clone runs:

- `anti-slop-pre-commit` runs gofmt over each staged Go file, staging the result, and refuses a
  file that is not formatted and has changes not staged. It then scans the staged changes for
  credentials with gitleaks through mise, so run `mise install --locked` first.
- `anti-slop-pre-push` refuses a push, with vet's output, when `go vet ./...` fails: vet compiles
  every package and its tests. A plain `git push` pushes HEAD, and the hook vets the checked-out
  tree.

[docs/init-checks/git-hooks.md](docs/init-checks/git-hooks.md) says what each runs and how init's
tests prove them. golangci-lint, govulncheck and the tests stay in CI and in `mise run lint`.

## Initialize project linting

Run `anti-slop init` from the project directory to generate native lint settings for its Go,
TypeScript and prose files. [Set up the locked tools, Git hook and CI reporter](docs/init.md).

## Working here

Read [AGENTS.md](AGENTS.md) for the project's rules. [docs/CLI.md](docs/CLI.md) holds the
command line's contract and rules, [docs/engineering.md](docs/engineering.md) the shared
engineering rules, [docs/go.md](docs/go.md) Go's, [docs/architecture/05-building-block-view.md](docs/architecture/05-building-block-view.md)
the layer boundaries, [docs/security.md](docs/security.md) the trust boundaries,
[docs/upgrading/0008-repository-tools.md](docs/upgrading/0008-repository-tools.md) how to move dependency pins,
[docs/CONFIG.md](docs/CONFIG.md) the rules for a configuration file the project owns, and
[docs/decisions/](docs/decisions/) its decision records.

## License and provenance

anti-slop is licensed under the [GNU Affero General Public License v3.0](LICENSE).
Copyright (C) 2026 donvargaxdev.
Its infrastructure comes from
donvargax's [itos](https://github.com/donvargax/itos) and
[itos-template](https://github.com/donvargax/itos-template), both AGPL, and reaches it under the
template's permission letting a project made from it choose its terms. The original projects and
third-party dependencies retain their own licenses and notices; [CONTRIBUTORS.md](CONTRIBUTORS.md) records the provenance.
