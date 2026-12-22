package project

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

func TestConfigurationPinsReuseAndWritesItsTasksForEveryProject(t *testing.T) {
	for name, stacks := range map[string]port.Stacks{
		"a prose project": {Prose: true},
		"a Go module":     {Go: true, Notices: "example.invalid/m"},
	} {
		files := ConfigurationWithoutNPMLock(stacks)
		manifest, lock := string(files["mise.toml"]), string(files["mise.lock"])
		for _, want := range []string{
			`"pipx:reuse" = { version = "6.3.0", extras = "charset-normalizer" }`,
			`"aqua:astral-sh/uv" = "0.13.6"`,
			"[tasks.reuse]\n",
			"run = \"reuse lint || test $? -eq 1\"\n",
			"[tasks.attribution]\n",
			"run = \"reuse spdx\"\n",
		} {
			if !strings.Contains(manifest, want) {
				t.Errorf("%s: mise.toml lacks %q:\n%s", name, want, manifest)
			}
		}
		want := "[[tools.\"pipx:reuse\"]]\nversion = \"6.3.0\"\nbackend = \"pipx:reuse\"\nspecifiers = [\"6.3.0\"]\n" +
			"uv = { path = \".mise/locks/pipx-reuse/6.3.0\", digest = \"sha256:84d629facffaff2d06a152c30b464004024597fad47beeea4cde22dfbf933f41\" }\n" +
			"options = { extras = \"charset-normalizer\" }\n"
		if !strings.Contains(lock, want) {
			t.Errorf("%s: mise.lock lacks %q:\n%s", name, want, lock)
		}
		graph := files[".mise/locks/pipx-reuse/6.3.0/uv.lock"]
		if got := fmt.Sprintf("sha256:%x", sha256.Sum256(graph)); got != "sha256:84d629facffaff2d06a152c30b464004024597fad47beeea4cde22dfbf933f41" {
			t.Errorf("%s: the uv lock has digest %s, which mise.lock does not pin", name, got)
		}
		if !strings.Contains(string(files[".mise/locks/pipx-reuse/6.3.0/pyproject.toml"]), `"reuse[charset-normalizer]==6.3.0"`) {
			t.Errorf("%s: the pyproject beside the uv lock does not require reuse 6.3.0 with its encoding detector", name)
		}
	}
}

func TestReuseStarterIsVersion1WithNoAnnotation(t *testing.T) {
	starter := ConfigurationWithoutNPMLock(port.Stacks{Prose: true})["REUSE.toml"]
	var parsed map[string]any
	if err := toml.Unmarshal(starter, &parsed); err != nil {
		t.Fatalf("the starter is not TOML: %v", err)
	}
	if len(parsed) != 1 || parsed["version"] != int64(1) {
		t.Errorf("the starter sets %v, want only version = 1", parsed)
	}
	if first, _, _ := strings.Cut(string(starter), "\n"); strings.Contains(first, "anti-slop init") {
		t.Errorf("the first line %q would make init replace the file the project edits", first)
	}
}
