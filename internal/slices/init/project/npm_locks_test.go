package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// TestShippedNPMLocksMatchThePins fails when a pin of Node, Oxlint or Landmines changes
// without the lock that ships with it. No registry is asked: it reads what init writes. To
// move the pins and the locks forward together, change the pin, then run
// go run ./tools/refresh-npm-locks.
func TestShippedNPMLocksMatchThePins(t *testing.T) {
	generated := ConfigurationWithoutNPMLock(port.Stacks{TypeScript: true})
	var lock struct {
		Tools map[string][]struct {
			Version string
			Aube    struct{ Path, Digest string }
		}
	}
	if err := toml.Unmarshal(generated["mise.lock"], &lock); err != nil {
		t.Fatalf("read the lock init writes: %v", err)
	}
	if node := lock.Tools["node"]; len(node) != 1 || "node = \""+node[0].Version+"\"\n" != nodeTool {
		t.Errorf("the shipped lock pins Node %+v, want the pin %q", node, strings.TrimSpace(nodeTool))
	}
	for _, tc := range []struct{ name, version, directory string }{
		{"oxlint", oxlintVersion, "npm-oxlint"},
		{"@interfere/landmines", landminesVersion, "npm-interfere-landmines"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := ".mise/locks/" + tc.directory + "/" + tc.version
			graphPath := folder + "/aube-lock.yaml"
			graph, manifest := generated[graphPath], generated[folder+"/package.json"]
			if len(graph) == 0 || len(manifest) == 0 {
				t.Fatalf("init writes no graph or package.json in %s for the pin %s", folder, tc.version)
			}
			var parsed struct{ Dependencies map[string]string }
			if err := json.Unmarshal(manifest, &parsed); err != nil || parsed.Dependencies[tc.name] != tc.version || len(parsed.Dependencies) != 1 {
				t.Errorf("%s/package.json depends on %v (%v), want only %s %s", folder, parsed.Dependencies, err, tc.name, tc.version)
			}
			if err := verifyPackages(graph, graphPath); err != nil {
				t.Error(err)
			}
			if err := verifyPeer("npm:"+tc.name, graph, graphPath); err != nil {
				t.Error(err)
			}
			if !bytes.Contains(graph, []byte(tc.name+"@"+tc.version)) || bytes.Contains(graph, []byte("overrides")) {
				t.Errorf("%s does not resolve %s %s, or keeps an override", graphPath, tc.name, tc.version)
			}
			entries := lock.Tools["npm:"+tc.name]
			digest := fmt.Sprintf("sha256:%x", sha256.Sum256(graph))
			if len(entries) != 1 || entries[0].Version != tc.version || entries[0].Aube.Path != folder || entries[0].Aube.Digest != digest {
				t.Errorf("the lock entry %+v does not pin %s %s to %s by %s", entries, tc.name, tc.version, folder, digest)
			}
		})
	}
}
