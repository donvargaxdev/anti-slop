# Attribution of copied code and text

- Start: `init/project/reuse.go`: the reuse pin, the starter `REUSE.toml`, the `reuse` and `attribution`
  tasks and the registration.
- Test: `go test ./features -run '^TestFeatures$' -scenarios='^@ID-INIT-20$'` (`features/init.feature`) with
  `ANTI_SLOP_FEATURES_BINARY_DRIVER=1`, over the binary, Git and the pinned reuse, with no `go.mod`.

## Attribution

Code or text copied into a repository, such as an adapted function, a vendored file or prompt wording from
another project, needs its credit. Init adopts the [REUSE specification](https://reuse.software) for it, so each
credit lives next to what it credits and two branches that each copy a file do not edit the same line of a
shared `NOTICE`. Every project gets it, whatever its language.

- A copied file carries `SPDX-FileCopyrightText` and `SPDX-License-Identifier` header lines. A file that takes
  no header (data, images, front matter) gets an annotation in `REUSE.toml`, keyed by path or glob.
- Init pins [reuse](https://github.com/fsfe/reuse-tool) in `mise.toml` and `mise.lock` (the `pipx:reuse` backend,
  installed by uv from the lock init writes under `.mise/locks/pipx-reuse/`, which `mise.lock` pins by digest).
  It installs the `charset-normalizer` extra, so reuse needs no system library to detect encodings, on Windows
  or a Mac included. mise 2026.12 installs a Python tool from a lock only when uv is a tool of the
  configuration, so init pins `aqua:astral-sh/uv` beside it, and a CI job that names its tools lists both.
- Init writes a `reuse` task, `reuse lint || test $? -eq 1`. It reports each file that lacks its information
  and does not fail on them, so a repository that has none yet adopts it on the first day. Call it in CI, and
  tighten it once the report is clean.
- Init writes an `attribution` task, `reuse spdx`, which prints the attribution list as an SPDX document for a
  project that ships one, in place of a hand-kept `NOTICE`.

Init writes `REUSE.toml` only when the project has none: a version 1 file with a commented example. It cannot
know who owns the project's files or under which licence, so it writes no annotation and certainly not
`path = "**"`, which would give a copied file with no header the project's own licence. List your own paths
in `REUSE.toml`, and put the text of each licence in `LICENSES/<SPDX-ID>.txt` (`reuse download <SPDX-ID>`). A
`REUSE.toml` you have is kept as it is, however it differs, and so are `LICENSE` and `LICENSES/`.

An existing `NOTICE` is left unchanged. Moving its lines into headers is the project's own step: init does
not read or rewrite it. Generated files (`mise.toml`, `mise.lock`, `.reviewdog.yml`, `anti-slop.yaml` and the
rest of init's output) need an annotation of their own paths like any other file.
