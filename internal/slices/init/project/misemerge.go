package project

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	miseFile = "mise.toml"
	lockFile = "mise.lock"
)

// MiseMerge is the result of merging init's mise.toml and mise.lock into the project's.
type MiseMerge struct {
	Mise, Lock []byte
	// MiseChanged and LockChanged say whether the merge changed what the project has,
	// which is nothing when each file already holds what init writes.
	MiseChanged, LockChanged bool
	// Notes say what init left as the project has it.
	Notes []string
	// Unlocked are the folders of the lock sidecars of the tools the project pins itself,
	// which init writes none of.
	Unlocked []string
}

// markOwned puts init's marker above each entry init writes into mise.toml: the keys ahead
// of the first table, the keys of every table but a task's, and each task's table.
func markOwned(generated string) string {
	doc := parseTOML(generated)
	for _, table := range doc.tables {
		if len(table.parts) > 0 && table.parts[0] == "tasks" {
			table.head = append([]string{ownedMarker}, table.head...)
			continue
		}
		for at := range table.items {
			table.items[at].head = append([]string{ownedMarker}, table.items[at].head...)
		}
	}
	return doc.String()
}

// MergeMise merges the generated mise.toml and mise.lock into the project's, which are nil
// when it has none. Everything init did not write stays, and an entry init wrote is updated
// in place while it still has init's marker. The lock follows the manifest: it keeps the
// entries of the tools the project pins, and replaces those of the tools init pins.
func MergeMise(existingMise, existingLock, generatedMise, generatedLock []byte) (MiseMerge, error) {
	haveMise, err := existingKeys(miseFile, existingMise)
	if err != nil {
		return MiseMerge{}, err
	}
	haveLock, err := existingKeys(lockFile, existingLock)
	if err != nil {
		return MiseMerge{}, err
	}
	merge := miseMerger{have: parseTOML(string(existingMise))}
	miseBefore := merge.have.String()
	lockBefore := parseTOML(string(existingLock)).String()
	ownedBefore := ownedPaths(merge.have)
	lockOwned := toolPaths(merge.owned())
	want := parseTOML(string(generatedMise))
	for _, table := range want.tables {
		if err := merge.table(table); err != nil {
			return MiseMerge{}, err
		}
	}
	merge.drop(want)
	lock, unlocked := mergeLock(string(existingLock), string(generatedLock), merge.owned(), merge.dropped)
	mise := merge.have.String()
	if err := verifyMerged(miseFile, haveMise, mise, ownedBefore); err != nil {
		return MiseMerge{}, err
	}
	if err := verifyMerged(lockFile, haveLock, lock, lockOwned); err != nil {
		return MiseMerge{}, err
	}
	return MiseMerge{
		Mise: []byte(mise), Lock: []byte(lock), MiseChanged: mise != miseBefore, LockChanged: lock != lockBefore,
		Notes: merge.notes, Unlocked: unlocked,
	}, nil
}

type miseMerger struct {
	have    *tomlDoc
	notes   []string
	dropped []string
}

// owned are the tools whose entry in the merged manifest is init's.
func (m *miseMerger) owned() []string {
	tools := m.have.find("tools")
	if tools == nil {
		return nil
	}
	var owned []string
	for _, item := range tools.items {
		if item.owned() {
			owned = append(owned, item.key)
		}
	}
	return owned
}

func (m *miseMerger) note(format string, args ...any) {
	m.notes = append(m.notes, miseFile+": "+fmt.Sprintf(format, args...))
}

func (m *miseMerger) table(want *tomlTable) error {
	held := m.have.find(want.id)
	switch {
	case held == nil:
		if err := m.have.conflict(want); err != nil {
			return err
		}
		m.have.add(m.unshadowed(want))
	case want.owned():
		m.wholeTable(held, want)
	default:
		m.items(held, want)
	}
	return nil
}

// conflict is an error when the project sets want's table with a dotted or inline key in
// the table above it, which a table header of init's could not sit beside.
func (d *tomlDoc) conflict(want *tomlTable) error {
	for depth := range want.parts {
		above := d.tables[0]
		if depth > 0 {
			above = d.find(tomlID(want.parts[:depth]))
		}
		if above == nil {
			continue
		}
		for _, item := range above.items {
			if item.parts[0] == want.parts[depth] {
				return fmt.Errorf("%s sets %s with a dotted or inline key, which init cannot merge into. "+
					"Write it as a [%s] table, then run init again", miseFile, displayID(want.id), displayID(want.id))
			}
		}
	}
	return nil
}

func (d *tomlDoc) add(want *tomlTable) {
	last := d.tables[len(d.tables)-1]
	if !last.endsBlank() {
		last.tail = append(last.tail, "")
	}
	added := cloneTable(want)
	added.tail = trimBlank(added.tail)
	d.tables = append(d.tables, added)
}

// wholeTable updates a table that is init's when it has its marker, and leaves the
// project's alone.
func (m *miseMerger) wholeTable(held, want *tomlTable) {
	if !held.owned() {
		if held.body() != want.body() {
			m.note("kept [%s] as the project has it; init writes its own", displayID(want.id))
		}
		return
	}
	held.head = append(slices.Clone(held.head[:markerAt(held.head)]), want.head...)
	held.header = want.header
	held.items = cloneTable(want).items
}

func (m *miseMerger) items(held, want *tomlTable) {
	for _, item := range want.items {
		at := held.find(item.key)
		switch {
		case at < 0 && m.shadowed(held, want, item):
			m.note("kept %s as the project has it, as a dotted key or table; init sets %s",
				displayID(tomlID(append(slices.Clone(want.parts), item.parts...))), item.value())
		case at < 0:
			held.items = append(held.items, cloneItem(item))
		case held.items[at].owned():
			held.items[at].head = append(slices.Clone(held.items[at].head[:markerAt(held.items[at].head)]), item.head...)
			held.items[at].lines = slices.Clone(item.lines)
		case held.items[at].value() != item.value():
			m.note("kept %s as the project has it: %s; init sets %s",
				displayID(tomlID(append(slices.Clone(want.parts), item.parts...))), held.items[at].value(), item.value())
		}
	}
}

// unshadowed is a table of init's without the items the project sets in tables of its own,
// which a new table of init's would otherwise set a second time.
func (m *miseMerger) unshadowed(want *tomlTable) *tomlTable {
	kept := cloneTable(want)
	kept.items = nil
	for _, item := range want.items {
		if m.shadowed(kept, want, item) {
			m.note("kept %s as the project has it, as a dotted key or table; init sets %s",
				displayID(tomlID(append(slices.Clone(want.parts), item.parts...))), item.value())
			continue
		}
		kept.items = append(kept.items, item)
	}
	return kept
}

// shadowed is whether the project already sets item under another spelling, a dotted key
// in the same table or a table of its own, which a second key of init's would collide with.
func (m *miseMerger) shadowed(held, want *tomlTable, item tomlItem) bool {
	for _, other := range held.items {
		if sharesPrefix(other.parts, item.parts) {
			return true
		}
	}
	full := append(slices.Clone(want.parts), item.parts...)
	for _, table := range m.have.tables[1:] {
		if table != held && len(table.parts) > len(want.parts) && sharesPrefix(table.parts, full) {
			return true
		}
	}
	return false
}

// sharesPrefix is whether one key is the other's prefix, or they are the same key.
func sharesPrefix(a, b []string) bool {
	n := min(len(a), len(b))
	return slices.Equal(a[:n], b[:n])
}

// drop removes what init wrote earlier and no longer writes: its tables and its items.
func (m *miseMerger) drop(want *tomlDoc) {
	for i := 0; i < len(m.have.tables); {
		held := m.have.tables[i]
		wanted := want.find(held.id)
		switch {
		case held.array:
		case held.owned() && wanted == nil:
			m.have.removeTable(i)
			continue
		default:
			m.dropItems(held, wanted)
		}
		i++
	}
}

func (m *miseMerger) dropItems(held, wanted *tomlTable) {
	for i := 0; i < len(held.items); {
		item := held.items[i]
		if item.owned() && (wanted == nil || wanted.find(item.key) < 0) {
			if held.id == "tools" {
				m.dropped = append(m.dropped, item.key)
			}
			held.removeItem(i)
			continue
		}
		i++
	}
}

// removeItem removes an item of init's, keeping the lines of the project's that sat around it.
func (t *tomlTable) removeItem(i int) {
	item := t.items[i]
	kept := append(slices.Clone(item.lead), item.head[:markerAt(item.head)]...)
	t.items = slices.Delete(t.items, i, i+1)
	if i < len(t.items) {
		t.items[i].lead = append(kept, t.items[i].lead...)
		return
	}
	t.tail = append(kept, t.tail...)
}

func (d *tomlDoc) removeTable(i int) {
	removed := d.tables[i]
	previous := d.tables[i-1]
	previous.tail = append(previous.tail, removed.head[:markerAt(removed.head)]...)
	d.tables = slices.Delete(d.tables, i, i+1)
}

// toolPaths are the key paths of the lock entries of tools, which init may replace.
func toolPaths(tools []string) [][]string {
	paths := make([][]string, len(tools))
	for i, tool := range tools {
		paths[i] = []string{"tools", tool}
	}
	return paths
}

func toolOf(table *tomlTable) string {
	if len(table.parts) < 2 || table.parts[0] != "tools" {
		return ""
	}
	return table.parts[1]
}

var sidecarFolder = regexp.MustCompile(`path = "([^"]+)"`)

// mergeLock puts the generated lock's entries for the tools init owns into the project's
// lock, in place of those it held for them and for the tools init no longer pins. Every
// other entry stays. It returns the sidecar folders of the generated entries it left out,
// which belong to tools the project pins itself.
func mergeLock(existing, generated string, owned, dropped []string) (string, []string) {
	have, want := parseTOML(existing), parseTOML(generated)
	if len(have.tables[0].items) == 0 {
		have.tables[0] = want.tables[0]
	}
	replaced := append(slices.Clone(owned), dropped...)
	emitted := make(map[string]bool)
	merged := []*tomlTable{have.tables[0]}
	for _, table := range have.tables[1:] {
		tool := toolOf(table)
		if !slices.Contains(replaced, tool) {
			merged = append(merged, table)
			continue
		}
		if !emitted[tool] {
			emitted[tool] = true
			merged = append(merged, ownedEntries(want, tool, owned)...)
		}
	}
	var unlocked []string
	for _, table := range want.tables[1:] {
		tool := toolOf(table)
		switch {
		case !slices.Contains(owned, tool):
			unlocked = append(unlocked, sidecarFolders(table)...)
		case !emitted[tool]:
			emitted[tool] = true
			merged = append(merged, ownedEntries(want, tool, owned)...)
		}
	}
	have.tables = merged
	for _, table := range merged[:len(merged)-1] {
		if !table.endsBlank() {
			table.tail = append(table.tail, "")
		}
	}
	return have.String(), unlocked
}

// ownedEntries are the generated lock's tables for a tool, none when the tool is not init's.
func ownedEntries(want *tomlDoc, tool string, owned []string) []*tomlTable {
	if !slices.Contains(owned, tool) {
		return nil
	}
	var tables []*tomlTable
	for _, table := range want.tables[1:] {
		if toolOf(table) == tool {
			tables = append(tables, cloneTable(table))
		}
	}
	return tables
}

func sidecarFolders(table *tomlTable) []string {
	var folders []string
	for _, item := range table.items {
		for _, found := range sidecarFolder.FindAllStringSubmatch(strings.Join(item.lines, "\n"), -1) {
			folders = append(folders, found[1])
		}
	}
	return folders
}
