# Init checks: where to start

One file here for each check `anti-slop init` configures, holding that check's lines for
`MAP.md`: where to start, the scenarios and the test command. A check adds its own file and
edits no list the other checks share.

A check is a file in `internal/slices/init/project` that calls `register` from its `init` with
a name and a plan: from the project's stacks, the tools it pins, the files it writes, its
Reviewdog runner and its mise tasks. `checks.go` there holds the registry and applies the
checks in the order of their names, and `checks_test.go` has `TestChecksRegisterThemselves`,
which adds a stand-in check from a file of its own. To add a check, add its file, its
template if it has one, its tests and its file here. Do not extend `port.Stacks` when the
check can read what it needs from the project, and do not edit `Disk.Configure`.
