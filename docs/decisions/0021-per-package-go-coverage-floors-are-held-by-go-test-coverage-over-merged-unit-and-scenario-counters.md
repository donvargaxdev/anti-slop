# Per-package Go coverage floors are held by go-test-coverage over merged unit and scenario counters

Partly superseded by decision 23: init no longer writes the script this record describes, and the floors are
held by `itos-cc coverage floors`, with the floors in `itos-cc.yaml`.

Issue [#33](https://github.com/donvargaxdev/anti-slop/issues/33), part of
[#29](https://github.com/donvargaxdev/anti-slop/issues/29), asks `anti-slop init` to
configure a coverage floor for each package of the roles decision 19 declares. Init writes
native configuration of an upstream tool and no check of its own.

Init plugs the floors in only for a project with a `go.mod`; without one it writes none of
them and still succeeds. The roles come from `--roles` or `anti-slop.yaml`. Init detects the
language, the module path and the tool configuration it finds, and guesses no role from a
directory's name. Until a role or a slice names a package, nothing is held: the check prints
the figures and passes.

Each package is held to 80% by itself. A package's figure is its own statements run over its
own statements, so a covered package never carries another, and the unit tests run without
`-coverpkg`, so a package is credited for what its own tests run. The check, `.anti-slop/coverage.sh`
(`mise run coverage`), runs the unit tests with a text profile and counters in one run, builds
the main packages with `go build -cover`, runs the scenario command it is given with `GOCOVERDIR`
set, joins the two sets of counters with `go tool covdata merge`, and hands go-test-coverage the
unit profile, which lists a package with no test at 0%, and the merged one. A package with no
statement has no figure and is skipped. When no package of a declared role has a statement the
check passes and says there is no floor to hold. Figures are go-test-coverage's: rounded to one
decimal, so 79.95% passes a floor of 80, and a package is never reported at 100% unless it is whole.

The floors are overrides of `.testcoverage.yml`, one for each glob of a role or slice, as regular
expressions that name whole package directories, never the path of a file, since the tool matches an
override against each file as well as each package (`internal/billing/**` is
`^internal/billing(/([^/]+/)*NAME)?$`, where NAME is any name that does not end in `.go`). Init
merges them into the file the project has and replaces only the
overrides it marked with a comment, `# anti-slop init: <owner>`, after the project's own, which the
tool applies first. It adds the profiles and a package threshold of 0 when the file sets none, and
refuses a file that is not one YAML mapping rather than lose a second document. The patterns are
also written one a line to `.anti-slop/coverage-floors.txt`, init's own file as the import policy is,
so the check can say which packages a floor holds. The root directory has no package name in
go-test-coverage: each file there is named alone, so `.` is the pattern `^[^/]+\.go$`.

go-test-coverage is pinned in `mise.toml` and `mise.lock` to an exact version with the SHA-256 of
each platform's archive, which the release publishes only as asset digests; each was downloaded and
hashed again. The version is the newest older than seven days when it was chosen.

Hooks are Git's own configuration hooks (Git 2.54 and later), which the project sets: the check is
slow, so `git config set hook.anti-slop-coverage.event pre-push` and
`git config set hook.anti-slop-coverage.command 'mise run coverage'`. Init writes no hook.

## Upstream tools considered

- [go-test-coverage](https://github.com/vladopajic/go-test-coverage) holds a threshold for each
  file, package and the total, with regular expression overrides by path, and names each package
  below its threshold. It is the only added tool.
- `go test -cover` and `go tool cover` report a figure and hold no floor.
- [golangci-lint](https://golangci-lint.run), [revive](https://github.com/mgechev/revive) and
  [Staticcheck](https://staticcheck.dev) judge source and not coverage.
- [gocovmerge](https://github.com/wadey/gocovmerge) merges text profiles. `go tool covdata` is in
  Go and merges the counters a `go build -cover` program writes, which a text profile cannot hold.

## Why they do not fit

No other tool holds a floor for each package from a profile of counters. go-test-coverage reads a
text profile, so the merge of counters is done by `go tool covdata` before it, and the roles reach it
only as the overrides init writes.
