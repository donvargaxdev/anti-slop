package project

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// ageGate is init's minimum_release_age for npm tools, "7d" in the generated configuration.
const ageGate = 7 * 24 * time.Hour

// TestPinnedNpmToolsAreOlderThanTheAgeGate reads publish times from testdata/npm-publish-times.json,
// which a pin bump updates with the registry's `time` map for the new version.
func TestPinnedNpmToolsAreOlderThanTheAgeGate(t *testing.T) {
	data, err := os.ReadFile("testdata/npm-publish-times.json")
	if err != nil {
		t.Fatal(err)
	}
	var published map[string]map[string]time.Time
	if err := json.Unmarshal(data, &published); err != nil {
		t.Fatal(err)
	}
	for name, version := range map[string]string{"oxlint": oxlintVersion, "@interfere/landmines": landminesVersion} {
		at, ok := published[name][version]
		if !ok {
			t.Errorf("testdata/npm-publish-times.json has no publish time for %s %s; add the registry's time entry", name, version)
			continue
		}
		if age := time.Since(at); age < ageGate {
			t.Errorf("%s %s was published %s, so it is younger than the %s age gate until %s",
				name, version, at.Format(time.RFC3339), ageGate, at.Add(ageGate).Format(time.RFC3339))
		}
	}
}
