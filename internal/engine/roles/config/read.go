package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/domain"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// maxSize bounds what is read: a configuration is a few lines.
const maxSize = 1 << 20

var plainTags = []string{"!!map", "!!seq", "!!str", "!!int", "!!bool", "!!null", "!!float"}

// parse reads data as YAML in JSON's data model, then as the format, and
// returns every problem at once, each named by the path of its key.
func parse(data []byte) (port.Config, []string) {
	root, problems := readDocument(data)
	if len(problems) > 0 {
		return port.Config{}, problems
	}
	var c port.Config
	top := mapping(root, "", &problems)
	for _, entry := range top {
		switch entry.key {
		case "version":
			c.Version = integer(entry.value, "version", &problems)
		case "go":
			c.Go, c.Renamed = readGo(entry.value, &problems)
		case "typescript":
			c.TypeScript, _, _ = readSection(entry.value, "typescript", &problems)
		case "doc_caps":
			c.DocCaps = readDocCaps(entry.value, &problems)
		default:
			problems = append(problems, entry.key+": is not a key of the format")
		}
	}
	if !slices.ContainsFunc(top, func(e pair) bool { return e.key == "version" }) {
		problems = append(problems, "version: is required")
	} else if len(problems) == 0 {
		problems = domain.Validate(c)
	}
	return c, problems
}

func readDocument(data []byte) (*yaml.Node, []string) {
	if len(data) > maxSize {
		return nil, []string{fmt.Sprintf("the file is larger than %d bytes", maxSize)}
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, []string{"the file holds no document"}
		}
		return nil, []string{"not YAML: " + err.Error()}
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, []string{"the file holds more than one document"}
	}
	var problems []string
	refuse(&doc, "", &problems)
	return doc.Content[0], problems
}

// refuse names what JSON cannot express: an alias, an anchor, a custom tag, a
// merge key, a key that is not a string and a key given twice.
func refuse(n *yaml.Node, path string, problems *[]string) {
	at := path
	if at == "" {
		at = "the document"
	}
	if n.Kind == yaml.AliasNode {
		*problems = append(*problems, at+": uses an alias")
		return
	}
	if n.Anchor != "" {
		*problems = append(*problems, at+": uses an anchor")
	}
	if n.Kind != yaml.DocumentNode && !slices.Contains(plainTags, n.ShortTag()) {
		*problems = append(*problems, fmt.Sprintf("%s: uses the tag %s", at, n.Tag))
	}
	seen := map[string]bool{}
	for i, child := range n.Content {
		childPath := path
		switch n.Kind {
		case yaml.SequenceNode:
			childPath = fmt.Sprintf("%s[%d]", path, i)
		case yaml.MappingNode:
			if i%2 == 1 {
				childPath = join(path, n.Content[i-1].Value)
				break
			}
			if child.Kind != yaml.ScalarNode || child.ShortTag() != "!!str" {
				*problems = append(*problems, at+": has a key that is not a string")
			} else if seen[child.Value] {
				*problems = append(*problems, join(path, child.Value)+": is given twice")
			}
			seen[child.Value] = true
		}
		refuse(child, childPath, problems)
	}
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

type pair struct {
	key   string
	value *yaml.Node
}

func mapping(n *yaml.Node, path string, problems *[]string) []pair {
	if n.Kind != yaml.MappingNode {
		*problems = append(*problems, fmt.Sprintf("%s: is not a mapping", pathOrTop(path)))
		return nil
	}
	var pairs []pair
	for i := 0; i < len(n.Content); i += 2 {
		pairs = append(pairs, pair{n.Content[i].Value, n.Content[i+1]})
	}
	return pairs
}

func pathOrTop(path string) string {
	if path == "" {
		return "the document"
	}
	return path
}

func integer(n *yaml.Node, path string, problems *[]string) int {
	var v int
	if n.ShortTag() != "!!int" || n.Decode(&v) != nil {
		*problems = append(*problems, path+": is not an integer")
	}
	return v
}

func text(n *yaml.Node, path string, problems *[]string) string {
	if n.ShortTag() != "!!str" {
		*problems = append(*problems, path+": is not a string")
		return ""
	}
	return n.Value
}

func list(n *yaml.Node, path string, problems *[]string) []*yaml.Node {
	if n.Kind != yaml.SequenceNode {
		*problems = append(*problems, path+": is not a list")
		return nil
	}
	return n.Content
}

func readGo(n *yaml.Node, problems *[]string) (port.Go, bool) {
	d, module, renamed := readSection(n, "go", problems)
	return port.Go{Module: module, Roles: d.Roles, Slices: d.Slices, CoreImports: d.CoreImports, CoreTestImports: d.CoreTestImports}, renamed
}

// readSection reads the section of a language: its roles, features and allowed packages. Only
// go has a module, and only go has the former names domain, cmd and slices to read.
func readSection(n *yaml.Node, language string, problems *[]string) (port.TypeScript, string, bool) {
	var d port.TypeScript
	var module string
	renamed := false
	given := map[string]bool{}
	for _, entry := range mapping(n, language, problems) {
		key := language + "." + entry.key
		given[entry.key] = true
		switch {
		case entry.key == "module" && language == "go":
			module = text(entry.value, key, problems)
		case entry.key == "roles":
			for i, item := range list(entry.value, key, problems) {
				name, paths := readNamed(item, fmt.Sprintf("%s[%d]", key, i), problems)
				current := name
				if language == "go" {
					current = domain.Canonical(name)
				}
				renamed = renamed || current != name
				d.Roles = append(d.Roles, port.Role{Name: current, Paths: paths})
			}
		case entry.key == "features", entry.key == "slices" && language == "go":
			renamed = renamed || entry.key == "slices"
			for i, item := range list(entry.value, key, problems) {
				name, paths := readNamed(item, fmt.Sprintf("%s[%d]", key, i), problems)
				d.Slices = append(d.Slices, port.Slice{Name: name, Paths: paths})
			}
		case entry.key == "core_imports":
			d.CoreImports = readStrings(entry.value, key, problems)
		case entry.key == "core_test_imports":
			d.CoreTestImports = readStrings(entry.value, key, problems)
		default:
			*problems = append(*problems, key+": is not a key of the format")
		}
	}
	if given["features"] && given["slices"] {
		*problems = append(*problems, "go.slices: is the former name of go.features, which is given too")
	}
	return d, module, renamed
}

func readStrings(n *yaml.Node, path string, problems *[]string) []string {
	var items []string
	for i, item := range list(n, path, problems) {
		items = append(items, text(item, fmt.Sprintf("%s[%d]", path, i), problems))
	}
	return items
}

// readDocCaps reads the map from a document's path to its cap. An empty map is kept, not
// nil, so a project that caps nothing is told from one that has not said.
func readDocCaps(n *yaml.Node, problems *[]string) map[string]int {
	caps := map[string]int{}
	for _, entry := range mapping(n, "doc_caps", problems) {
		caps[entry.key] = integer(entry.value, "doc_caps."+entry.key, problems)
	}
	return caps
}

func readNamed(n *yaml.Node, path string, problems *[]string) (string, []string) {
	var name string
	var paths []string
	for _, entry := range mapping(n, path, problems) {
		key := path + "." + entry.key
		switch entry.key {
		case "name":
			name = text(entry.value, key, problems)
		case "paths":
			for i, item := range list(entry.value, key, problems) {
				paths = append(paths, text(item, fmt.Sprintf("%s[%d]", key, i), problems))
			}
		default:
			*problems = append(*problems, key+": is not a key of the format")
		}
	}
	return name, paths
}
