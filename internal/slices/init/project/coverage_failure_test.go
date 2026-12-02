package project

import (
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestConfigurationOfFloorsItCannotEncodeFails(t *testing.T) {
	// A pattern that is not UTF-8 cannot be written into the coverage tool's YAML.
	stacks := floorStacks(t, group{"role-bad", []string{"^\xff$"}})
	if got := ConfigurationWithoutNPMLock(stacks); got != nil {
		t.Errorf("ConfigurationWithoutNPMLock of an unencodable floor = %d files, want none", len(got))
	}
	if got, err := configuration(t.Context(), stacks); err == nil {
		t.Errorf("configuration of an unencodable floor = %d files, want a failure", len(got))
	}
}

func TestMappingOfRefusesWhatIsNotOneDocument(t *testing.T) {
	for name, doc := range map[string]yaml.Node{
		"a bare scalar":     {Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"},
		"two documents":     {Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}, {Kind: yaml.MappingNode}}},
		"an empty document": {Kind: yaml.DocumentNode},
	} {
		root, fresh, err := mappingOf(&doc)
		if err == nil || root != nil || fresh {
			t.Errorf("%s: mappingOf = %v, %v, %v, want a refusal", name, root, fresh, err)
		}
	}
}
