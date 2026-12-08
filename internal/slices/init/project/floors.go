package project

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"go.yaml.in/yaml/v4"
)

// floorsMerge puts init's floors entry into the coverage.floors of an itos-cc.yaml the
// project has. The project's own entries, its other coverage keys such as
// scenario_command, and every other key stay as they are, comments included. The entry init
// owns, the one that carries the marker, is replaced by the generated one, or dropped when
// init now has none, and the keys it leaves empty go with it. It comes after the project's
// entries, and the first entry that matches a package gives its floor, so the project's
// own rules win.
//
// generated is nil when the project declares no globs. It reports whether the file
// changed.
func floorsMerge(existing, generated []byte) ([]byte, bool, error) {
	m := &yamlMerge{name: floorsFile}
	doc, err := m.parse(existing)
	if err != nil {
		return nil, false, err
	}
	var wanted []*yaml.Node
	if generated != nil {
		want, err := m.parse(generated)
		if err != nil {
			return nil, false, fmt.Errorf("the generated %s is not YAML: %w", floorsFile, err)
		}
		wanted = want.Content[0].Content[1].Content[1].Content
	}
	before, err := encodeYAML(doc)
	if err != nil {
		return nil, false, err
	}
	if err := replaceFloors(doc.Content[0], wanted); err != nil {
		return nil, false, err
	}
	after, err := encodeYAML(doc)
	if err != nil {
		return nil, false, err
	}
	return after, !bytes.Equal(before, after), nil
}

// MergeFloors is floorsMerge for an adapter that holds the project's files itself, such as
// the fake the contract suite holds to the disk adapter.
func MergeFloors(existing, generated []byte) ([]byte, bool, error) {
	return floorsMerge(existing, generated)
}

// replaceFloors drops init's entries from root's coverage.floors and appends wanted.
func replaceFloors(root *yaml.Node, wanted []*yaml.Node) error {
	if len(wanted) == 0 && !holdsOwnedFloor(root) {
		return nil
	}
	coverageAt := lookup(root, "coverage")
	if coverageAt < 0 {
		if len(wanted) == 0 {
			return nil
		}
		root.Content = append(root.Content, scalarKey("coverage"), &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
		coverageAt = len(root.Content) - 2
	}
	coverage := root.Content[coverageAt+1]
	if err := mappingOrNull(coverage, "coverage"); err != nil {
		return err
	}
	floorsAt := lookup(coverage, "floors")
	if floorsAt < 0 {
		if len(wanted) == 0 {
			return nil
		}
		coverage.Content = append(coverage.Content, scalarKey("floors"), &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"})
		floorsAt = len(coverage.Content) - 2
	}
	floors := coverage.Content[floorsAt+1]
	if floors.Kind == yaml.ScalarNode && floors.Tag == "!!null" {
		*floors = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	}
	if floors.Kind != yaml.SequenceNode {
		return fmt.Errorf("%s: coverage.floors is not a list. Make it one, then run init again", floorsFile)
	}
	held := len(floors.Content)
	floors.Content = slices.DeleteFunc(floors.Content, owned)
	removed := held != len(floors.Content)
	floors.Style &^= yaml.FlowStyle
	for _, entry := range wanted {
		floors.Content = append(floors.Content, claim(clone(entry)))
	}
	if len(floors.Content) == 0 && removed {
		coverage.Content = slices.Delete(coverage.Content, floorsAt, floorsAt+2)
	}
	if len(coverage.Content) == 0 && removed {
		root.Content = slices.Delete(root.Content, coverageAt, coverageAt+2)
	}
	return nil
}

// mappingOrNull refuses a value that is not a mapping and turns an empty one into a mapping.
func mappingOrNull(n *yaml.Node, name string) error {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		*n = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: %s is not a mapping. Make it one, then run init again", floorsFile, name)
	}
	return nil
}

func scalarKey(name string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}
}

// holdsOwnedFloor is whether root has a coverage.floors entry that init wrote.
func holdsOwnedFloor(root *yaml.Node) bool {
	coverageAt := lookup(root, "coverage")
	if coverageAt < 0 || root.Content[coverageAt+1].Kind != yaml.MappingNode {
		return false
	}
	coverage := root.Content[coverageAt+1]
	floorsAt := lookup(coverage, "floors")
	return floorsAt >= 0 && slices.ContainsFunc(coverage.Content[floorsAt+1].Content, owned)
}

// planFloors is what writing init's floors into itos-cc.yaml has to do: create the file
// from generated when the project has none, merge into the one it has, and leave it alone
// when there is nothing to put in it and nothing of init's to take out. coverage is
// whether the project has the coverage check at all; one that has not keeps its file.
func planFloors(root configurationRoot, generated files, coverage bool) (fileMerge, error) {
	data := take(generated, floorsFile)
	if !coverage {
		return fileMerge{action: keep}, nil
	}
	if err := checkParents(root, floorsFile); err != nil {
		return fileMerge{}, err
	}
	info, err := root.Lstat(floorsFile)
	switch {
	case errors.Is(err, fs.ErrNotExist) && data != nil:
		return fileMerge{name: floorsFile, action: create, data: data}, nil
	case errors.Is(err, fs.ErrNotExist):
		return fileMerge{action: keep}, nil
	case err != nil:
		return fileMerge{}, err
	case !info.Mode().IsRegular():
		return fileMerge{}, errors.New(floorsFile + " must be a regular file")
	}
	existing, err := root.ReadFile(floorsFile)
	if err != nil {
		return fileMerge{}, err
	}
	merged, changed, err := floorsMerge(existing, data)
	switch {
	case err != nil:
		return fileMerge{}, err
	case !changed:
		return fileMerge{action: keep}, nil
	}
	return fileMerge{name: floorsFile, action: replace, data: merged}, nil
}
