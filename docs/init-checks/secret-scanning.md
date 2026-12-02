# Secret scanning

- Start: `init/project/secrets.go`: the gitleaks pin, the `secrets` task, the commands of the task and
  of the pre-commit hook, and the registration.
- Test: `go test ./features -run TestInitSecretScan` (`features/init_secrets_test.go`) over the
  binary, real Git hooks and the pinned gitleaks, with a Go module and with no `go.mod`.

## Secret scanning

Every project gets secret scanning with [gitleaks](https://github.com/gitleaks/gitleaks) (MIT), whether or not
it has a `go.mod`. It guards credentials a person or a coding agent can commit by accident: API keys, model
subscription tokens and cloud keys. A token that is pushed is copied within minutes, so the check fails before
the merge, in CI, and before the commit, in the hook.

Init writes a `secrets` task in `mise.toml`, one line, which scans every commit with the pinned gitleaks and
redacts what it finds:

```text
gitleaks git --redact --verbose --no-banner --no-color
```

A finding names its rule, file and line, and never prints the secret. gitleaks is pinned in `mise.toml` and
`mise.lock` to an exact version with the checksum of each release archive, which `mise install --locked`
verifies. Init also adds the scan of the staged changes to the `anti-slop-pre-commit` hook (see Git hooks),
after the Go formatter, so the scan reads what the commit will hold. Staging a secret refuses the commit.
`git commit --no-verify` skips the hook, so the task in CI is the check that stays.

Init writes no gitleaks configuration. gitleaks reads a `.gitleaks.toml` in the project's root, so one you have
is used as it is and a later init leaves it alone. To keep gitleaks's own rules beside yours, put
`[extend]` with `useDefault = true` in it. Init writes no script under `.anti-slop/`.

Run the scan in CI on each pull request and push by calling the task. The checkout needs the whole history,
since the task scans every commit, and a pull request can scan the commits it brings with a range:
`mise exec -- gitleaks git --redact --verbose --log-opts="origin/main..HEAD"`.

```yaml
- uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
  with:
    fetch-depth: 0
- run: mise install --locked
- run: mise run secrets
```

The first run reports secrets committed before the project adopted the scan. Init rewrites no history: revoke
each credential it finds, which is the response to a leak, and then record the finding in a
`.gitleaksignore` file or an allowlist in `.gitleaks.toml`. gitleaks does not know every format, and the scan
finds nothing it has no rule for.

GitHub push protection, where it is available, complements the check but does not replace it. It covers only
public repositories, unless the organization pays for Advanced Security, and only the token formats of GitHub's
partners, at the time of the push to GitHub. gitleaks also covers private repositories, other hosts and custom
patterns.
