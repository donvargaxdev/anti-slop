package project

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

//go:embed templates/coverage.sh
var coverageScript []byte

//go:embed templates/coverage.toml
var coverageTask string

// coverageScriptFile is the check's script, the same for every project.
const coverageScriptFile = ".anti-slop/coverage.sh"

// coverageProfiles are the profiles the script writes: the unit tests' own, which names
// every package with statements, and the unit and scenario counters merged.
const coverageProfiles = ".anti-slop/coverage/unit.out,.anti-slop/coverage/merged.out"

// ownerNote marks an override init wrote, so a later init finds it again.
const ownerNote = "anti-slop init: "

// coverageConfigMax is the largest .testcoverage.yml init reads.
const coverageConfigMax = 1 << 20

// renderFloors is the list of packages the floors hold, a pattern a line.
func renderFloors(floors rolesport.Floors) []byte {
	var b strings.Builder
	b.WriteString(port.LayerHeader)
	for _, g := range floors.Groups {
		for _, pattern := range g.Patterns {
			b.WriteString(pattern + "\n")
		}
	}
	return []byte(b.String())
}

// MergeCoverageConfig is the coverage tool's configuration after init: existing,
// whatever the project already has, with its own settings kept as they are, and
// the floors of the declared roles laid over it as overrides. An override init
// wrote earlier is replaced or removed, and one the project wrote stays first,
// where the tool lets the first rule that matches decide. What is absent and
// needed is added: the profiles the check writes and a package threshold of 0,
// so nothing is held until a role is declared. existing is returned untouched
// when nothing in it needs to change, and nil existing gives a new file.
func MergeCoverageConfig(existing []byte, floors rolesport.Floors) ([]byte, error) {
	if len(existing) > coverageConfigMax {
		return nil, fmt.Errorf("%s is larger than %d bytes", port.CoverageFile, coverageConfigMax)
	}
	doc, err := parseCoverageConfig(existing)
	if err != nil {
		return nil, err
	}
	root, fresh, err := mappingOf(&doc)
	if err != nil {
		return nil, err
	}
	changed := fresh
	changed = ensure(root, "profile", scalar(coverageProfiles)) || changed
	changed = ensureThreshold(root) || changed
	changed = setOverrides(root, floors) || changed
	if !changed {
		return existing, nil
	}
	var out bytes.Buffer
	if fresh {
		out.WriteString(port.CoverageHeader)
	}
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	err = errors.Join(encoder.Encode(&doc), encoder.Close())
	return out.Bytes(), err
}

// mappingOf is the mapping at the top of doc, and whether it had to make one.
func mappingOf(doc *yaml.Node) (*yaml.Node, bool, error) {
	if doc.Kind == 0 {
		root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		*doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
		return root, true, nil
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return nil, false, errors.New(port.CoverageFile + " is not a single document")
	}
	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		*root = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		return root, true, nil
	}
	if root.Kind != yaml.MappingNode {
		return nil, false, errors.New(port.CoverageFile + " is not a mapping")
	}
	return root, false, nil
}

func scalar(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func integer(value int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(value)}
}

// lookup is the value mapping holds under key, nil when it holds none.
func lookup(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

// ensure adds key with value to mapping unless it has the key, and says whether it did.
func ensure(mapping *yaml.Node, key string, value *yaml.Node) bool {
	if lookup(mapping, key) != nil {
		return false
	}
	mapping.Content = append(mapping.Content, scalar(key), value)
	return true
}

// ensureThreshold gives the project the package threshold of 0 it has by default
// when it sets none, so the file says that nothing is held until a role names a package.
func ensureThreshold(root *yaml.Node) bool {
	threshold := lookup(root, "threshold")
	if threshold == nil {
		inner := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		inner.Content = []*yaml.Node{scalar("package"), integer(0)}
		return ensure(root, "threshold", inner)
	}
	if threshold.Kind != yaml.MappingNode {
		return false
	}
	return ensure(threshold, "package", integer(0))
}

// setOverrides replaces the overrides init wrote earlier with those of floors,
// after the project's own, and drops the key when no override is left.
func setOverrides(root *yaml.Node, floors rolesport.Floors) bool {
	list := lookup(root, "override")
	if list != nil && list.Kind != yaml.SequenceNode {
		return false
	}
	var kept []*yaml.Node
	if list != nil {
		for _, item := range list.Content {
			if !ownedOverride(item) {
				kept = append(kept, item)
			}
		}
	}
	ours := overrides(floors)
	if list == nil && len(ours) == 0 {
		return false
	}
	before := list
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, scalar("override"), list)
	}
	next := append(kept, ours...)
	if before != nil && sameOverrides(list.Content, next) {
		return false
	}
	list.Content = next
	if len(next) == 0 {
		dropKey(root, "override")
	}
	return true
}

func dropKey(mapping *yaml.Node, key string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
			return
		}
	}
}

// ownedOverride is whether init wrote the override item: its path carries the note.
func ownedOverride(item *yaml.Node) bool {
	if item.Kind != yaml.MappingNode {
		return false
	}
	path := lookup(item, "path")
	return path != nil && strings.HasPrefix(path.LineComment, "# "+ownerNote)
}

// overrides is an item for each pattern of each group, the first one of a group
// naming it in the note beside its path.
func overrides(floors rolesport.Floors) []*yaml.Node {
	var items []*yaml.Node
	for _, g := range floors.Groups {
		for _, pattern := range g.Patterns {
			path := scalar(pattern)
			path.LineComment = "# " + ownerNote + g.Name
			item := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			item.Content = []*yaml.Node{scalar("path"), path, scalar("threshold"), integer(floors.Percent)}
			items = append(items, item)
		}
	}
	return items
}

// sameOverrides is whether the two lists hold the same items, as the tool reads them.
func sameOverrides(a, b []*yaml.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameItem(a[i], b[i]) {
			return false
		}
	}
	return true
}

func sameItem(a, b *yaml.Node) bool {
	pathA, noteA, thresholdA, okA := itemFields(a)
	pathB, noteB, thresholdB, okB := itemFields(b)
	if !okA || !okB {
		return a == b
	}
	return pathA == pathB && noteA == noteB && thresholdA == thresholdB
}

// itemFields are the path, the note beside it and the threshold of an override
// item, and whether it has both a path and a threshold.
func itemFields(item *yaml.Node) (string, string, string, bool) {
	path, threshold := lookup(item, "path"), lookup(item, "threshold")
	if path == nil || threshold == nil {
		return "", "", "", false
	}
	return path.Value, path.LineComment, threshold.Value, true
}

// parseCoverageConfig reads the one document of data, and nothing for a file
// with none. A second document would be lost when the file is written back, so
// it is refused.
func parseCoverageConfig(data []byte) (yaml.Node, error) {
	var doc yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return doc, fmt.Errorf("%s is not YAML: %w", port.CoverageFile, err)
	}
	var more yaml.Node
	if err := decoder.Decode(&more); !errors.Is(err, io.EOF) {
		return doc, fmt.Errorf("%s is not YAML with one document: it holds more than one", port.CoverageFile)
	}
	return doc, nil
}
