# Secret scanning

- Start: `init/project/secrets.go` (the gitleaks pin, the `secrets` task and its registration),
  the commands in `init/port/project.go` and the hook list in `init/domain/init.go`.
- Test: `go test ./features -run TestInitSecretScan` (`features/init_secrets_test.go`) over the
  binary, real Git hooks and the pinned gitleaks, with a Go module and with no `go.mod`.
