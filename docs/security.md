# Security and trust boundaries

Do not put credentials in committed files, fixtures or logs. The project's owner and module
path identify a public project, not authentication data.

The analyzer commands load Go packages matching the patterns supplied by the caller.

Dependencies are locked with go.mod/go.sum and verified in CI. Tools keep their checked pins,
upstream identities, licenses and notices. Go's vulnerability scan examines used dependencies,
including test dependencies and the standard library. Mutation proof and its CI sample judge
recorded behavior; these controls do not isolate untrusted programs.

gitleaks is pinned in `mise.toml` and `mise.lock`, and CI runs `mise run secrets` over the
commits each push or pull request brings.

A template's own check commands can execute programs; run them only in an environment
appropriate to that trust.
