// Package version is the version anti-slop says it is, and the commit
// it was built from. Harvested from the owner's itos-template's internal/
// version, which took it from itos's.
//
// The version is the release's tag, written nowhere in the tree: a release's
// build stamps it into the binary with -ldflags
// "-X github.com/donvargaxdev/anti-slop/internal/version.stamp=<v>", as
// the scenario harness stamps the binary it builds. A binary built without
// the stamp says the module version Go records: the release's for
// `go install github.com/donvargaxdev/anti-slop/cmd/anti-slop@<x>`. A go build
// in a checkout records a pseudo-version from git (v0.0.0-<time>-<commit>,
// +dirty with changes), which names no release, so it says Dev too, as does
// a build that records none (go run, go test, -buildvcs=false).
//
// The commit is stamped beside the version: a release's build sets it with
// "-X github.com/donvargaxdev/anti-slop/internal/version.commit=<id>",
// GoReleaser's full commit, and the scenario harness sets a known one. A
// binary built without the stamp says the vcs.revision Go records for a build
// in a checkout; one that records none (go install of a module, go run, go
// test, a build with -buildvcs=false) knows no commit, and says none.
package version

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// stamp is the version, and commit the full id of the commit the binary was
// built from, each set at link time (-ldflags -X).
var stamp, commit string

// Dev is what a binary says it is when it was built with neither the stamp
// nor a module version: Go's own word for it.
const Dev = "(devel)"

// Version is the version this binary says it is: the stamp, else the module
// version Go recorded, without its leading v, else Dev.
func Version() string {
	if stamp != "" {
		return stamp
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		return fromModule(info.Main.Version)
	}
	return Dev
}

// pseudoVersion matches the pseudo-version forms the Go modules reference
// documents (vX.0.0-<time>-<rev>, vX.Y.Z-pre.0.<time>-<rev> and
// vX.Y.(Z+1)-0.<time>-<rev>), with any build metadata such as +dirty or
// +incompatible.
var pseudoVersion = regexp.MustCompile(
	`^v[0-9]+\.(0\.0-|[0-9]+\.[0-9]+-([^+]*\.)?0\.)[0-9]{14}-[A-Za-z0-9]+(\+[0-9A-Za-z.-]+)?$`)

// fromModule reads a module version as Go records it ("v0.6.0", or "(devel)"
// when it knows none). A pseudo-version, which a go build in a checkout
// records, names no release and reads as Dev.
func fromModule(v string) string {
	if v == "" || v == Dev || pseudoVersion.MatchString(v) {
		return Dev
	}
	return strings.TrimPrefix(v, "v")
}

// Commit is the full id of the commit this binary was built from: the
// stamp, else the vcs.revision Go recorded, else "", when it knows none.
func Commit() string {
	info, _ := debug.ReadBuildInfo()
	return commitOf(commit, info)
}

// commitOf is the commit a binary stamped with stamped and built as info
// says was built from; info is nil when Go recorded no build info.
func commitOf(stamped string, info *debug.BuildInfo) string {
	if stamped != "" {
		return stamped
	}
	if info == nil {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value
		}
	}
	return ""
}

// Text is what program --version and program version print: "<program>
// <version>", then "commit <id>" on a second line when the build knows its
// commit.
func Text(program string) string {
	return text(program, Version(), Commit())
}

func text(program, version, commit string) string {
	if commit == "" {
		return program + " " + version
	}
	return program + " " + version + "\ncommit " + commit
}
