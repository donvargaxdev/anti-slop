# Vulnerability check

- Start: `init/project/vulncheck.go`, its pin, its runner and its registration.
- Test: `go test ./features -run TestInitGoVulnerabilityCheck` (`features/init_vulncheck_test.go`)
  over the binary against a fixture database and module proxy.
