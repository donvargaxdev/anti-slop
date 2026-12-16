// Package project is the disk adapter of the init port: start with checks.go, the registry each check registers itself in.
//
// Each check lives in a file of its own here, with its lines in docs/init-checks; start with
// that folder's README.md. The native configuration templates are in templates. An existing
// .golangci.yml or .custom-gcl.yml is merged by golangci.go over the YAML merge in
// yamlmerge.go, which is init itself and no check; its scenarios are in
// features/init_golangci_test.go, its notes on Disk.Notes, and docs/init.md describes it.
// The TypeScript locks are not resolved when init runs: npm.go and templates/npm ship them.
package project
