package project

import (
	"strings"
	"testing"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

func TestRenderLayersExcludesTheCopiedLicenceSources(t *testing.T) {
	policy := string(renderLayers(rolesport.Layers{Components: []rolesport.Component{{Name: "unassigned", Dirs: []string{"."}, Any: true}}}))
	want := "exclude:\n  - \".anti-slop\"\n  - \"third_party/licenses\"\ncomponents:\n"
	if !strings.Contains(policy, want) {
		t.Errorf("the policy lacks %q:\n%s", want, policy)
	}
}
