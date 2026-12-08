package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// ownedMarker heads every entry init adds to a YAML file the project owns. An entry
// that carries it is init's: a later init updates it in place, and drops it when init
// no longer wants it. Deleting the line hands the entry to the project.
const ownedMarker = "# anti-slop init: managed by init, which updates it on a later run. Delete this line to make it yours."

// yamlMerge is how init merges its generated YAML file into one the project has.
type yamlMerge struct {
	// name is the file, for the messages.
	name string
	// check refuses a file that is not the kind init merges into.
	check func(root *yaml.Node) error
	// kept are the dotted paths init never adds: it only says when the project
	// holds a different value or none.
	kept map[string]bool
	// closed are the dotted paths of mappings the project holds that init adds no
	// entry to, so as not to change what the project set; it only says where its
	// values differ.
	closed map[string]bool
	// lists are the dotted paths of the lists whose entries init merges one by one,
	// with the identity of an entry.
	lists map[string]func(*yaml.Node) string
	notes []string
	// doc is the project's document, whose aliases a merge may have to expand.
	doc *yaml.Node
}

// merge returns existing with generated's entries added, the notes on what it left
// as the project has it, and whether it changed anything. Everything else in existing,
// comments and order included, stays.
func (m *yamlMerge) merge(existing, generated []byte) ([]byte, bool, error) {
	root, err := m.parse(existing)
	if err != nil {
		return nil, false, err
	}
	want, err := m.parse(generated)
	if err != nil {
		return nil, false, fmt.Errorf("the generated %s is not YAML: %w", m.name, err)
	}
	before, err := encodeYAML(root)
	if err != nil {
		return nil, false, err
	}
	m.doc = root
	m.mapping("", root.Content[0], want.Content[0])
	after, err := encodeYAML(root)
	if err != nil {
		return nil, false, err
	}
	return after, !bytes.Equal(before, after), nil
}

// parse reads data as one YAML document holding a mapping.
func (m *yamlMerge) parse(data []byte) (*yaml.Node, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s cannot be parsed as YAML: %w. Fix the file, then run init again", m.name, err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s holds more than one YAML document. Keep one, then run init again", m.name)
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not a YAML mapping. Make it one, then run init again", m.name)
	}
	if m.check != nil {
		if err := m.check(root); err != nil {
			return nil, err
		}
	}
	return &doc, nil
}

func encodeYAML(doc *yaml.Node) ([]byte, error) {
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := errors.Join(encoder.Encode(doc), encoder.Close()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func owned(key *yaml.Node) bool {
	return slices.Contains(strings.Split(key.HeadComment, "\n"), ownedMarker)
}

// claim marks a node init made, whose comments are none, as init's.
func claim(n *yaml.Node) *yaml.Node {
	n.HeadComment = ownedMarker
	return n
}

// clone copies n without its comments or anchors: an alias is copied as what it refers
// to, so the copy shares nothing with the node it came from.
func clone(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		return clone(n.Alias)
	}
	c := *n
	c.Anchor = ""
	c.HeadComment, c.LineComment, c.FootComment = "", "", ""
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, child := range n.Content {
		c.Content[i] = clone(child)
	}
	return &c
}

func lookup(mapping *yaml.Node, name string) int {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == name {
			return i
		}
	}
	return -1
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// mapping merges want's entries into target, which the project holds.
func (m *yamlMerge) mapping(path string, target, want *yaml.Node) {
	wanted := make(map[string]bool)
	for i := 0; i+1 < len(want.Content); i += 2 {
		key, value := want.Content[i], want.Content[i+1]
		wanted[key.Value] = true
		if m.closed[path] && lookup(target, key.Value) < 0 {
			continue
		}
		m.entry(join(path, key.Value), target, key, value)
	}
	for i := 0; i+1 < len(target.Content); {
		if owned(target.Content[i]) && !wanted[target.Content[i].Value] {
			target.Content = slices.Delete(target.Content, i, i+2)
			continue
		}
		i += 2
	}
}

func (m *yamlMerge) entry(path string, target, key, value *yaml.Node) {
	at := lookup(target, key.Value)
	if m.kept[path] {
		m.keep(path, target, at, value)
		return
	}
	if at < 0 {
		m.add(path, target, key, value)
		return
	}
	held := target.Content[at]
	m.detach(target.Content[at+1])
	current := target.Content[at+1]
	if owned(held) {
		*current = *clone(value)
		return
	}
	if current.Kind == yaml.ScalarNode && current.Tag == "!!null" && value.Kind != yaml.ScalarNode {
		*current = yaml.Node{Kind: value.Kind, Tag: value.Tag}
	}
	switch {
	case current.Kind == yaml.MappingNode && value.Kind == yaml.MappingNode:
		m.mapping(path, current, value)
	case current.Kind == yaml.SequenceNode && value.Kind == yaml.SequenceNode && m.lists[path] != nil:
		m.list(m.lists[path], current, value)
	default:
		m.differs(path, current, value)
	}
}

// detach makes the node a merge is about to change its own: a node that is an alias
// becomes a copy of what it refers to, and each alias to a node that holds an anchor
// becomes a copy of it, so the merge changes no other entry of the project's. The
// node keeps its comments and its anchor.
func (m *yamlMerge) detach(n *yaml.Node) {
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		head, line, foot := n.HeadComment, n.LineComment, n.FootComment
		*n = *clone(n.Alias)
		n.HeadComment, n.LineComment, n.FootComment = head, line, foot
		return
	}
	if n.Anchor == "" {
		return
	}
	var expand func(parent *yaml.Node)
	expand = func(parent *yaml.Node) {
		for i, child := range parent.Content {
			if child.Kind == yaml.AliasNode && child.Alias == n {
				fresh := clone(n)
				fresh.HeadComment, fresh.LineComment, fresh.FootComment = child.HeadComment, child.LineComment, child.FootComment
				parent.Content[i] = fresh
				continue
			}
			expand(child)
		}
	}
	expand(m.doc)
}

// add puts an entry the project lacks into target. One that holds a path init
// keeps is added entry by entry, so that path is not set.
func (m *yamlMerge) add(path string, target, key, value *yaml.Node) {
	if value.Kind == yaml.MappingNode && m.holdsKept(path) {
		added := &yaml.Node{Kind: yaml.MappingNode, Tag: value.Tag}
		target.Content = append(target.Content, clone(key), added)
		m.mapping(path, added, value)
		return
	}
	target.Content = append(target.Content, claim(clone(key)), clone(value))
}

func (m *yamlMerge) holdsKept(path string) bool {
	for kept := range m.kept {
		if strings.HasPrefix(kept, path+".") {
			return true
		}
	}
	return false
}

// keep notes a value init would set where the project sets another or none.
func (m *yamlMerge) keep(path string, target *yaml.Node, at int, value *yaml.Node) {
	if at < 0 {
		m.notes = append(m.notes, fmt.Sprintf("%s: left %s unset as the project has it; init sets %s", m.name, path, value.Value))
		return
	}
	m.differs(path, target.Content[at+1], value)
}

func (m *yamlMerge) differs(path string, current, value *yaml.Node) {
	if current.Kind != yaml.ScalarNode || value.Kind != yaml.ScalarNode || current.Value == value.Value {
		return
	}
	m.notes = append(m.notes, fmt.Sprintf("%s: kept %s: %s as the project has it; init sets %s", m.name, path, current.Value, value.Value))
}

// list merges want's entries into target one by one: an entry the project has is
// kept, or updated if it is init's, and one it lacks is added. An entry of init's that
// want no longer holds is dropped.
func (m *yamlMerge) list(identity func(*yaml.Node) string, target, want *yaml.Node) {
	target.Style &^= yaml.FlowStyle
	wanted := make(map[string]bool)
	for _, item := range want.Content {
		id := identity(item)
		wanted[id] = true
		at := slices.IndexFunc(target.Content, func(held *yaml.Node) bool { return identity(held) == id })
		switch {
		case at < 0:
			target.Content = append(target.Content, claim(clone(item)))
		case owned(target.Content[at]):
			*target.Content[at] = *claim(clone(item))
		}
	}
	target.Content = slices.DeleteFunc(target.Content, func(held *yaml.Node) bool {
		return owned(held) && !wanted[identity(held)]
	})
}

// scalarIdentity identifies an entry by its value.
func scalarIdentity(n *yaml.Node) string { return n.Value }

// fieldIdentity identifies a mapping entry, or a bare string, by one field.
func fieldIdentity(field string) func(*yaml.Node) string {
	return func(n *yaml.Node) string {
		if n.Kind == yaml.MappingNode {
			if at := lookup(n, field); at >= 0 {
				return n.Content[at+1].Value
			}
		}
		return n.Value
	}
}

// contentIdentity identifies an entry by all it holds.
func contentIdentity(n *yaml.Node) string {
	var decoded any
	decodeErr := n.Decode(&decoded)
	data, err := json.Marshal(decoded)
	if errors.Join(decodeErr, err) != nil {
		return n.Value
	}
	return string(data)
}
