// Package pinned tests the pinned-tools launcher in tools/bin/pinned against a local release server.
//
// The pins themselves are in mise.toml and mise.lock, which `anti-slop init` merges its marked
// entries into, and CI installs them with .github/actions/mise. tools/bin/pinned still launches
// the nightly's tools until their steps move. Run `go test ./tools/pinned/...`; the package
// holds no code.
package pinned
