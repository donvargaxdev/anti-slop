# Coverage task

- Start: `init/project/coverage.go` (the pin, the task and the generated floors), `floors.go` (the merge
  into `itos-cc.yaml`) and `templates/coverage.toml`, one line of `itos-cc coverage floors`.
- Test: `go test ./features -run 'TestInitWritesNoScripts|TestInitGoCoverageFloors'`
  (`features/init_scripts_test.go`, `features/init_coverage_floors_test.go`) over the binary and the pinned
  itos-cc; `go test ./internal/slices/init/project -run 'Floors|ItosCC'` for the merge.

## Coverage floors

A project with a `go.mod` gets the pinned `"github:donvargax/itos-cc" = "0.62.0"` in `mise.toml`, with the
release checksums in `mise.lock`, and a `coverage` task of one line, `itos-cc coverage floors`. A project
without a `go.mod` gets neither the task nor the pin. itos-cc measures each package, merges the unit tests'
counters with those of the scenario command, rounds a figure to one decimal and compares each package with
its floor; init does none of that.

Each glob of the declared roles and slices in `anti-slop.yaml` is held to 80%, as one entry of
`coverage.floors` in `itos-cc.yaml`, which carries the `# anti-slop init:` marker. Init writes the file when
the project has none and merges into the one it has: the project's other keys, such as
`coverage.scenario_command`, `coverage.binaries` and `coverage.default_floor`, and its own `floors` entries
stay, and init's entry comes after them, since the first entry that matches a package gives its floor. A later
init replaces the marked entry when the roles change and removes it, with the keys it leaves empty, when no
role or slice is declared; deleting the marker hands the entry to the project. With no declared glob init
writes no file, and the task reports each package's figure and passes. `itos-cc coverage floors --report-only`
reports without holding a floor.

```sh
mise run coverage
```
