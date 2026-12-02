# Init checks: where to start

One file here for each check `anti-slop init` configures, holding that check's lines for
`MAP.md` (where to start, the scenarios and the test command) and its section of the
documentation. A check adds its own file and edits no list the other checks share.

A check is a file in `internal/slices/init/project` that calls `register` from its `init` with
a name, the name of its file here and a plan: from the project's stacks, the tools it pins, the
files it writes, its Reviewdog runner, its mise tasks and its commands in the Git hooks. A hook
command carries a stage, `hookRewrite` for a command that may change the staged files and
`hookInspect` for one that only reads them, so the order of the commands comes from what they
do and not from a list. `checks.go` there holds the registry and applies the checks in the
order of their names, and `checks_test.go` has `TestChecksRegisterThemselves`, which adds a
stand-in check that uses every one of these from a file of its own.

To add a check, add its file, its template if it has one, its tests and its file here. Do not
extend `port.Stacks` when the check can read what it needs from the project, and do not edit
`Disk.Configure`. Four things are shared files that a check must not edit, and tests hold them:

- the init port (`internal/slices/init/port/project.go`): `TestInitPortSurfaceIsFixed`;
- `internal/slices/init/domain/init.go`, which names no check's values:
  `TestInitSharedFilesNameNoCheck`;
- the init entry of `MAP.md`, which names no check: `TestInitSharedFilesNameNoCheck`;
- `docs/init.md`, which has no section for a check: `TestInitSharedFilesNameNoCheck`.

A change that adds a check and edits one of them is reported on the pull request by
`go run ./tools/bin/shared-files -base <revision>` (decision 61), which only warns.
