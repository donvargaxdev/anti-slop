# Document size caps

- Start: `init/project/doccaps.go`, its rule, its sections and its registration; the caps are read
  in `engine/roles/config`, and `Run` in `init/domain/init.go` passes them on.
- Test: `go test ./features -run TestInitDocCaps` (`features/init_doc_caps_test.go`) over the binary,
  and `go test ./internal/engine/roles/...`.

## Document size caps

Agents read some documents whole at every start, and they stay useful only while they stay short.
`anti-slop.yaml` holds a cap for each as the map `doc_caps`, from the path of a document to the most
characters it may hold, which is its size in bytes for ASCII text. Init writes these on its first run, and a
later init keeps what the project edited or added there:

```yaml
doc_caps:
  AGENTS.md: 8192
  MAP.md: 2048
  docs/architecture/01-introduction-and-goals.md: 2048
  docs/architecture/02-architecture-constraints.md: 2048
  docs/architecture/09-architecture-decisions.md: 2048
```

`doc_caps: {}` says the project caps nothing, and init then writes no cap. A path is a file of the project
written from its root with `/`, in letters, digits and `-_./`. No glob is allowed: each path is a section of
`.vale.ini`.

Every project gets them, with or without a `go.mod`, and the check needs no program of its own. From the map
init writes the native Vale configuration, for a project with prose, which every capped `.md` is:

- one rule for each distinct cap, `.anti-slop/vale/Cap<size>/Size.yml`, an `occurrence` rule with `scope: raw`
  and `token: '(?s).'`, which fails a file of more than `max` characters;
- one `.vale.ini` section for each path, which names that style, and `ai-tells` too for a prose file, because
  the last section that matches a file sets all of its styles. `.vale.ini` follows the map, so a later init
  replaces it while it begins with its header line.

`mise run lint` reports a document over its cap, naming the file, its size and the cap. Vale never checks a
file that is not there, so the defaults fit a project without the template's layout. A finding is about the
whole file and Vale puts it on the first line, so it would show only when the change touched that line behind
Reviewdog's diff filter. The prose runner leaves the cap rules out (`--filter`), and the lint task runs
`.anti-slop/reviewdog-caps.yml` first, with `-filter-mode=nofilter`. A cap that is no longer in the map leaves
its rule file in `.anti-slop/vale`, where no section names it.

Raising a cap is a decision, not a fix: shorten the document first.
