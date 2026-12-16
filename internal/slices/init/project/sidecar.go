package project

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"path"
	"regexp"
)

// lockedGraph is the entry of a mise.lock that pins the aube graph in a folder under
// .mise/locks/ by its digest.
var lockedGraph = regexp.MustCompile(`(?m)^aube = \{ path = "([^"]+)", digest = "(sha256:[0-9a-f]+)" \}\r?$`)

// LockedSidecar is whether the lock sidecar called name, which holds existing, is an aube graph
// an earlier init wrote and the project has not edited since. A graph has no header, so the
// project's own mise.lock tells it apart: it pins the folder's graph by its digest, and a
// graph that still has that digest is as the lock tool wrote it. The package.json beside the
// graph is never replaced this way: the releases write it alike, so one that differs is the
// project's. project reads a file of the project and says whether it has one.
func LockedSidecar(name string, existing []byte, project func(name string) ([]byte, bool)) bool {
	folder := path.Dir(name)
	if path.Base(name) != "aube-lock.yaml" || path.Dir(path.Dir(folder)) != ".mise/locks" {
		return false
	}
	lock, ok := project("mise.lock")
	if !ok {
		return false
	}
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(bytes.ReplaceAll(existing, []byte("\r\n"), []byte("\n"))))
	for _, found := range lockedGraph.FindAllSubmatch(lock, -1) {
		if string(found[1]) == folder && string(found[2]) == digest {
			return true
		}
	}
	return false
}
