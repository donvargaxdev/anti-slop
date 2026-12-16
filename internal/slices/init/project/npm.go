package project

import (
	_ "embed"
	"strings"
)

// The npm tools' locks ship with the release: they are resolved once, not on the day init
// runs, so a release writes the same bytes whatever the registry has published since.
// templates/npm holds them. Its mise.lock has the entries of Node and of the two tools,
// whose aube digests are those of the graphs, and each tool's folder holds the aube graph and
// the package.json mise reads beside it. RefreshNPMLocks (tools/refresh-npm-locks) is the one step that moves them
// forward, and TestShippedNPMLocksMatchThePins fails when a pin and its lock differ.

//go:embed templates/npm/mise.lock
var npmToolsLock string

//go:embed templates/npm/oxlint/aube-lock.yaml
var oxlintGraph []byte

//go:embed templates/npm/oxlint/package.json
var oxlintManifest []byte

//go:embed templates/npm/landmines/aube-lock.yaml
var landminesGraph []byte

//go:embed templates/npm/landmines/package.json
var landminesManifest []byte

// npmSidecarFolder is the folder under .mise/locks/ where mise keeps the graph of an npm
// tool's pin.
func npmSidecarFolder(directory, version string) string {
	return ".mise/locks/" + directory + "/" + version
}

// shippedNPMLock writes the sidecars of the npm tools into generated and returns the lock
// entries that pin them.
func shippedNPMLock(generated files) string {
	for _, sidecar := range []struct {
		folder          string
		graph, manifest []byte
	}{
		{npmSidecarFolder("npm-oxlint", oxlintVersion), oxlintGraph, oxlintManifest},
		{npmSidecarFolder("npm-interfere-landmines", landminesVersion), landminesGraph, landminesManifest},
	} {
		generated[sidecar.folder+"/aube-lock.yaml"] = sidecar.graph
		generated[sidecar.folder+"/package.json"] = sidecar.manifest
	}
	return strings.TrimRight(npmToolsLock, "\n") + "\n"
}
