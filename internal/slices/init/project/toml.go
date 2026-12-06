package project

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// tomlItem is one key and its value in a TOML table, with the lines that go with it.
type tomlItem struct {
	// lead are the blank and detached comment lines before the item.
	lead []string
	// head are the comment lines directly above the item.
	head []string
	// lines are the item's own lines: more than one for an array or a string that spans lines.
	lines []string
	parts []string
	key   string
}

// tomlTable is a table header with its items. The first table of a document holds the keys
// ahead of any header and has no header of its own.
type tomlTable struct {
	id     string
	parts  []string
	array  bool
	head   []string
	header string
	items  []tomlItem
	// tail are the blank and detached comment lines after the last item.
	tail []string
}

// tomlDoc is a TOML file read as lines, which it writes back as it read them. It is not a
// TOML parser: it knows tables, keys and where a value ends, which is all a merge needs.
type tomlDoc struct{ tables []*tomlTable }

const partSeparator = "\x00"

func tomlID(parts []string) string { return strings.Join(parts, partSeparator) }

func displayID(id string) string { return strings.ReplaceAll(id, partSeparator, ".") }

// tomlScan follows a value across the lines of a statement: it knows when a string or an
// array is still open.
type tomlScan struct {
	multi string
	depth int
}

func (s *tomlScan) done() bool { return s.multi == "" && s.depth == 0 }

func (s *tomlScan) feed(text string) {
	for i := 0; i < len(text); {
		switch {
		case s.multi != "":
			i = s.insideMultiline(text, i)
		case strings.HasPrefix(text[i:], `"""`):
			s.multi, i = `"""`, i+3
		case strings.HasPrefix(text[i:], `'''`):
			s.multi, i = `'''`, i+3
		case text[i] == '"' || text[i] == '\'':
			i = skipQuoted(text, i)
		case text[i] == '#':
			return
		case text[i] == '[' || text[i] == '{':
			s.depth++
			i++
		case text[i] == ']' || text[i] == '}':
			s.depth = max(s.depth-1, 0)
			i++
		default:
			i++
		}
	}
}

func (s *tomlScan) insideMultiline(text string, i int) int {
	if s.multi == `"""` && text[i] == '\\' {
		return i + 2
	}
	if strings.HasPrefix(text[i:], s.multi) {
		s.multi = ""
		return i + 3
	}
	return i + 1
}

// skipQuoted is the index after the string that starts at text[i], or the end of text for a
// string that does not close on its line.
func skipQuoted(text string, i int) int {
	quote := text[i]
	for i++; i < len(text); i++ {
		switch {
		case quote == '"' && text[i] == '\\':
			i++
		case text[i] == quote:
			return i + 1
		}
	}
	return len(text)
}

// tomlKey reads a dotted key from the start of text, and returns its parts and what follows.
func tomlKey(text string) ([]string, string) {
	var parts []string
	i := 0
	for {
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		start := i
		if i < len(text) && (text[i] == '"' || text[i] == '\'') {
			i = skipQuoted(text, i)
			parts = append(parts, unquoteKey(text[start:i]))
		} else {
			for i < len(text) && !strings.ContainsRune(" \t.=]#", rune(text[i])) {
				i++
			}
			parts = append(parts, text[start:i])
		}
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if i >= len(text) || text[i] != '.' {
			return parts, text[i:]
		}
		i++
	}
}

func unquoteKey(quoted string) string {
	if quoted[0] == '"' {
		if value, err := strconv.Unquote(quoted); err == nil {
			return value
		}
	}
	return strings.Trim(quoted, `"'`)
}

type tomlKind int

const (
	tomlBlank tomlKind = iota
	tomlComment
	tomlHeader
	tomlPair
)

func kindOf(first string) tomlKind {
	trimmed := strings.TrimSpace(first)
	switch {
	case trimmed == "":
		return tomlBlank
	case strings.HasPrefix(trimmed, "#"):
		return tomlComment
	case strings.HasPrefix(trimmed, "["):
		return tomlHeader
	}
	return tomlPair
}

// statement is the lines from lines[i] that make up one blank line, comment, header or
// key with its value, and the index after them.
func statement(lines []string, i int) ([]string, int) {
	var scan tomlScan
	j := i
	for j < len(lines) {
		scan.feed(lines[j])
		j++
		if scan.done() {
			break
		}
	}
	return lines[i:j], j
}

// splitHead divides the lines gathered before a statement into the lines before its head
// and the comment lines directly above it.
func splitHead(pending []string) (lead, head []string) {
	at := len(pending)
	for at > 0 && strings.TrimSpace(pending[at-1]) != "" {
		at--
	}
	return slices.Clone(pending[:at]), slices.Clone(pending[at:])
}

func parseTOML(data string) *tomlDoc {
	doc := &tomlDoc{tables: []*tomlTable{{}}}
	if data == "" {
		return doc
	}
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	current := doc.tables[0]
	var pending []string
	for i := 0; i < len(lines); {
		var stmt []string
		stmt, i = statement(lines, i)
		switch kindOf(stmt[0]) {
		case tomlBlank, tomlComment:
			pending = append(pending, stmt...)
		case tomlHeader:
			lead, head := splitHead(pending)
			current.tail = append(current.tail, lead...)
			current = headerTable(stmt[0], head)
			doc.tables = append(doc.tables, current)
			pending = nil
		case tomlPair:
			lead, head := splitHead(pending)
			parts, _ := tomlKey(stmt[0])
			current.items = append(current.items, tomlItem{
				lead: lead, head: head, lines: slices.Clone(stmt), parts: parts, key: tomlID(parts),
			})
			pending = nil
		}
	}
	current.tail = append(current.tail, pending...)
	return doc
}

func headerTable(line string, head []string) *tomlTable {
	name := strings.TrimSpace(line)
	array := strings.HasPrefix(name, "[[")
	name = strings.TrimPrefix(strings.TrimPrefix(name, "["), "[")
	parts, _ := tomlKey(name)
	return &tomlTable{id: tomlID(parts), parts: parts, array: array, head: head, header: line}
}

func (t *tomlTable) lines() []string {
	var out []string
	out = append(out, t.head...)
	if t.header != "" {
		out = append(out, t.header)
	}
	for _, item := range t.items {
		out = append(out, item.lead...)
		out = append(out, item.head...)
		out = append(out, item.lines...)
	}
	return append(out, t.tail...)
}

// String is the document's lines, with no blank line at the end.
func (d *tomlDoc) String() string {
	var out []string
	for _, table := range d.tables {
		out = append(out, table.lines()...)
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

func (d *tomlDoc) find(id string) *tomlTable {
	for _, table := range d.tables {
		if table.id == id && !table.array {
			return table
		}
	}
	return nil
}

func (t *tomlTable) find(key string) int {
	return slices.IndexFunc(t.items, func(item tomlItem) bool { return item.key == key })
}

func (t *tomlTable) endsBlank() bool {
	lines := t.lines()
	return len(lines) == 0 || strings.TrimSpace(lines[len(lines)-1]) == ""
}

func trimBlank(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func cloneItem(item tomlItem) tomlItem {
	item.lead = nil
	item.head = slices.Clone(item.head)
	item.lines = slices.Clone(item.lines)
	return item
}

func cloneTable(t *tomlTable) *tomlTable {
	c := *t
	c.head = slices.Clone(t.head)
	c.items = make([]tomlItem, len(t.items))
	for i, item := range t.items {
		c.items[i] = cloneItem(item)
	}
	c.tail = slices.Clone(t.tail)
	return &c
}

// markerAt is where init's marker is among head lines, -1 when there is none.
func markerAt(head []string) int {
	return slices.IndexFunc(head, func(line string) bool { return strings.TrimSpace(line) == ownedMarker })
}

func (i tomlItem) owned() bool { return markerAt(i.head) >= 0 }

func (t *tomlTable) owned() bool { return markerAt(t.head) >= 0 }

// value is the text of an item after its key, which tells whether two items set the same
// thing.
func (i tomlItem) value() string {
	_, rest := tomlKey(i.lines[0])
	lines := append([]string{strings.TrimPrefix(strings.TrimSpace(rest), "=")}, i.lines[1:]...)
	for at := range lines {
		lines[at] = strings.TrimSpace(lines[at])
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// body is what a table holds, which tells whether two tables set the same things.
func (t *tomlTable) body() string {
	var out []string
	for _, item := range t.items {
		out = append(out, item.key+"="+item.value())
	}
	return strings.Join(out, "\n")
}

// check is an error naming the first line that is neither a key with a value nor a
// well-formed table header, so that a merge never writes into a file that is not TOML.
func (d *tomlDoc) check(name string) error {
	for _, table := range d.tables {
		if table.header != "" && !headerClosed(table.header) {
			return fmt.Errorf("%s cannot be parsed as TOML: %q is not a table header. Fix the file, then run init again", name, table.header)
		}
		for _, item := range table.items {
			_, rest := tomlKey(item.lines[0])
			if !strings.HasPrefix(strings.TrimSpace(rest), "=") {
				return fmt.Errorf("%s cannot be parsed as TOML: %q is not a key with a value. Fix the file, then run init again", name, item.lines[0])
			}
		}
	}
	return nil
}

func headerClosed(header string) bool {
	name := strings.TrimSpace(header)
	double := strings.HasPrefix(name, "[[")
	name = strings.TrimPrefix(strings.TrimPrefix(name, "["), "[")
	_, rest := tomlKey(name)
	rest = strings.TrimSpace(rest)
	if double {
		return strings.HasPrefix(rest, "]]")
	}
	return strings.HasPrefix(rest, "]")
}
