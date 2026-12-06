package project

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

// The merge edits mise.toml and mise.lock as text, to keep the project's comments and
// layout, and a text edit can be wrong. A real parser gates it: it reads the project's file
// before the merge, and the merged file before it is written, which must hold every key the
// project had that init does not own.

// tomlKeys parses data as TOML and returns each key it sets, as the path of table names and
// the key, mapped to the value it holds. A table with no key holds a path of its own.
func tomlKeys(data []byte) (map[string]string, error) {
	var parsed map[string]any
	if err := toml.Unmarshal(data, &parsed); err != nil {
		return nil, errors.New(oneLine(err))
	}
	keys := make(map[string]string)
	flatten(keys, nil, parsed)
	return keys, nil
}

// existingKeys are the keys of the project's own file, which init refuses when it is not
// TOML.
func existingKeys(name string, data []byte) (map[string]string, error) {
	keys, err := tomlKeys(data)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be parsed as TOML (%s). Fix the file, then run init again", name, err)
	}
	return keys, nil
}

func oneLine(err error) string {
	var detail *toml.DecodeError
	if errors.As(err, &detail) {
		line, column := detail.Position()
		return fmt.Sprintf("line %d, column %d: %s", line, column, detail.Error())
	}
	return err.Error()
}

func flatten(keys map[string]string, path []string, value any) {
	switch typed := value.(type) {
	case map[string]any:
		if len(typed) == 0 && len(path) > 0 {
			keys[tomlID(path)] = "{}"
		}
		for _, key := range slices.Sorted(maps.Keys(typed)) {
			flatten(keys, append(slices.Clone(path), key), typed[key])
		}
	case []any:
		if len(typed) == 0 {
			keys[tomlID(path)] = "[]"
		}
		for at, element := range typed {
			if table, ok := element.(map[string]any); ok {
				flatten(keys, append(slices.Clone(path), fmt.Sprintf("[%d]", at)), table)
				continue
			}
			keys[tomlID(append(slices.Clone(path), fmt.Sprintf("[%d]", at)))] = fmt.Sprintf("%#v", element)
		}
	default:
		keys[tomlID(path)] = fmt.Sprintf("%#v", typed)
	}
}

// ownedPaths are the key paths init may change or remove from the project's document: the
// entries that carry its marker. A table with the marker owns every key under it.
func ownedPaths(doc *tomlDoc) [][]string {
	var owned [][]string
	for _, table := range doc.tables {
		if table.owned() {
			owned = append(owned, table.parts)
			continue
		}
		for _, item := range table.items {
			if item.owned() {
				owned = append(owned, append(slices.Clone(table.parts), item.parts...))
			}
		}
	}
	return owned
}

// lostKeys are the keys before holds that after lacks or changed, outside the paths init
// owns.
func lostKeys(before, after map[string]string, owned [][]string) []string {
	var lost []string
	for _, path := range slices.Sorted(maps.Keys(before)) {
		if underAny(path, owned) {
			continue
		}
		if now, ok := after[path]; !ok || now != before[path] {
			lost = append(lost, displayID(path))
		}
	}
	return lost
}

func underAny(path string, owned [][]string) bool {
	for _, prefix := range owned {
		id := tomlID(prefix)
		if path == id || strings.HasPrefix(path, id+partSeparator) {
			return true
		}
	}
	return false
}

// verifyMerged is an error when the merged file is not TOML, or has lost a key the project
// had, so that a merge never writes a file that is not the project's with init's entries.
func verifyMerged(name string, before map[string]string, merged string, owned [][]string) error {
	after, err := tomlKeys([]byte(merged))
	if err != nil {
		return fmt.Errorf("init would write a %s that cannot be parsed as TOML (%s). "+
			"Nothing was written. Fix the file, then run init again", name, err)
	}
	if lost := lostKeys(before, after, owned); len(lost) > 0 {
		return fmt.Errorf("init would lose %s from %s. Nothing was written. Fix the file, then run init again",
			strings.Join(lost, ", "), name)
	}
	return nil
}
