package domain

import (
	"bytes"
	"context"
	"sort"
	"strings"
	"unicode"

	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
)

const ToolsDir = "tools"

func Check(ctx context.Context, changes port.Changes, base, decisionsDir string) ([]string, port.Failure) {
	snapshot, failure := changes.Read(ctx, base, decisionsDir)
	if failure != nil {
		return nil, failure
	}
	packages := make(map[string]bool)
	for _, file := range snapshot.BaseGo {
		if file.Package == "main" {
			packages[directory(file.Path)] = true
		}
	}

	var findings []string
	for _, file := range snapshot.Added {
		if ctx.Err() != nil {
			return nil, &port.Cancelled{}
		}
		if isDecision(file, decisionsDir) {
			return nil, nil
		}
		if strings.HasPrefix(file.Path, ToolsDir+"/") && newProgram(file, packages) {
			findings = append(findings, file.Path)
		}
	}
	sort.Strings(findings)
	return findings, nil
}

func newProgram(file port.File, packages map[string]bool) bool {
	if file.Executable && bytes.HasPrefix(file.Content, []byte("#!")) {
		return true
	}
	if file.Package != "main" {
		return false
	}
	dir := directory(file.Path)
	if packages[dir] {
		return false
	}
	packages[dir] = true
	return true
}

func directory(name string) string {
	return name[:strings.LastIndexByte(name, '/')]
}

func isDecision(file port.File, decisionsDir string) bool {
	if !strings.HasPrefix(file.Path, decisionsDir+"/") || !strings.HasSuffix(file.Path, ".md") {
		return false
	}
	const candidates = "Upstream tools considered"
	const rationale = "Why they do not fit"
	activeSections := make(map[string]int)
	sectionsWithText := make(map[string]bool)
	openHeading := func(title string, level int) {
		for section, sectionLevel := range activeSections {
			if level <= sectionLevel {
				delete(activeSections, section)
			}
		}
		if title == candidates || title == rationale {
			activeSections[title] = level
		}
	}
	recordText := func(text string) {
		if strings.ContainsFunc(text, unicode.IsLetter) {
			for section := range activeSections {
				sectionsWithText[section] = true
			}
		}
	}
	var paragraph []string
	flushParagraph := func() {
		recordText(strings.Join(paragraph, " "))
		paragraph = paragraph[:0]
	}
	var fence decisionFence
	var inComment bool
	for content := string(file.Content); content != ""; {
		line, rest, _ := strings.Cut(content, "\n")
		var headingLevel int
		if !inComment {
			if fence.skip(line) {
				flushParagraph()
				content = rest
				continue
			}
			if level := setextLevel(line); level != 0 {
				if len(paragraph) != 0 {
					openHeading(strings.Join(paragraph, " "), level)
					paragraph = paragraph[:0]
				}
				content = rest
				continue
			}
			headingLevel = atxLevel(line)
		}
		line, content = visibleDecisionText(content, line, rest, &inComment, headingLevel == 0)
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			flushParagraph()
		case headingLevel != 0:
			flushParagraph()
			openHeading(atxTitle(line[headingLevel:]), headingLevel)
		case afterListMarker(line) != line:
			flushParagraph()
			recordText(line)
		default:
			paragraph = append(paragraph, line)
		}
	}
	flushParagraph()
	return sectionsWithText[candidates] && sectionsWithText[rationale]
}

func atxLevel(line string) int {
	text := strings.TrimRight(strings.TrimLeftFunc(line, unicode.IsSpace), "\r\n")
	heading := strings.TrimLeft(text, "#")
	level := len(text) - len(heading)
	if level > 6 {
		return 0
	}
	if heading != "" && heading[0] != ' ' && heading[0] != '\t' {
		return 0
	}
	return level
}

func atxTitle(heading string) string {
	section := strings.TrimSpace(heading)
	withoutHashes := strings.TrimRight(section, "#")
	if title := strings.TrimRight(withoutHashes, " \t"); title != withoutHashes {
		section = title
	}
	return section
}

func setextLevel(line string) int {
	line = strings.TrimRight(line, " \t\r\n")
	marker := strings.TrimLeft(line, " ")
	if marker == "" || len(line)-len(marker) >= 4 {
		return 0
	}
	switch {
	case strings.Trim(marker, "=") == "":
		return 1
	case strings.Trim(marker, "-") == "":
		return 2
	default:
		return 0
	}
}

func visibleDecisionText(content, line, rest string, inComment *bool, multiline bool) (string, string) {
	lineEnd := len(line)
	var visible strings.Builder
	for {
		if *inComment {
			_, tail, closed := strings.Cut(line, "-->")
			if !closed {
				return visible.String(), rest
			}
			*inComment = false
			line = tail
		}
		start := strings.IndexAny(line, "`<\\")
		if start < 0 {
			visible.WriteString(line)
			return visible.String(), rest
		}
		visible.WriteString(line[:start])
		line = line[start:]
		switch {
		case line[0] == '`':
			opening := lineEnd - len(line)
			end := inlineCodeEnd(content, opening, multiline)
			visible.WriteString(content[opening:end])
			if end > lineEnd {
				tail, afterLine, _ := strings.Cut(content[end:], "\n")
				lineEnd = end + len(tail)
				rest = afterLine
			}
			line = content[end:lineEnd]
		case strings.HasPrefix(line, "<!--"):
			visible.WriteByte(' ')
			*inComment = true
			line = line[len("<!--"):]
		case strings.HasPrefix(line, "\\`"), strings.HasPrefix(line, "\\\\"), strings.HasPrefix(line, "\\<"):
			visible.WriteString(line[:2])
			line = line[2:]
		default:
			visible.WriteByte(line[0])
			line = line[1:]
		}
	}
}

func inlineCodeEnd(content string, opening int, multiline bool) int {
	fromOpening := content[opening:]
	width := len(fromOpening) - len(strings.TrimLeft(fromOpening, "`"))
	afterOpening := opening + width
	offset := afterOpening
	for line := range strings.Lines(content[afterOpening:]) {
		if offset != afterOpening && (!multiline || !continuesInline(line)) {
			break
		}
		for rest := line; ; {
			start := strings.IndexByte(rest, '`')
			if start < 0 {
				break
			}
			closing := rest[start:]
			rest = strings.TrimLeft(closing, "`")
			if len(closing)-len(rest) == width {
				return offset + len(line) - len(rest)
			}
		}
		offset += len(line)
	}
	return afterOpening
}

func continuesInline(line string) bool {
	text := strings.TrimSpace(line)
	if text == "" || atxLevel(line) != 0 || setextLevel(line) != 0 {
		return false
	}
	marker, _ := openingFence(text)
	return marker == ""
}

type decisionFence struct {
	marker string
	indent int
}

func (f *decisionFence) skip(line string) bool {
	text := strings.TrimLeft(line, " ")
	indent := len(line) - len(text)
	if f.marker != "" {
		if strings.TrimSpace(text) == "" {
			return true
		}
		if indent >= f.indent {
			marker, rest := fenceMarker(text)
			if indent-f.indent < 4 && strings.HasPrefix(marker, f.marker) && strings.TrimSpace(rest) == "" {
				*f = decisionFence{}
			}
			return true
		}
		*f = decisionFence{}
	}
	if indent >= 4 || strings.HasPrefix(text, "\t") {
		return true
	}
	marker, prefix := openingFence(text)
	if marker == "" {
		return false
	}
	if prefix != 0 {
		prefix += indent
	}
	*f = decisionFence{marker: marker, indent: prefix}
	return true
}

func openingFence(text string) (marker string, listPrefix int) {
	afterMarker := afterListMarker(text)
	marker, rest := fenceMarker(afterMarker)
	if strings.HasPrefix(marker, "`") && strings.Contains(rest, "`") {
		return "", 0
	}
	return marker, len(text) - len(afterMarker)
}

func afterListMarker(text string) string {
	end := strings.IndexAny(text, " \t")
	if end < 1 {
		return text
	}
	marker := text[:end]
	switch marker {
	case "-", "+", "*":
		return strings.TrimLeft(text[end:], " \t")
	}
	if end < 2 || end > 10 || !strings.ContainsAny(marker[end-1:], ".)") {
		return text
	}
	if strings.Trim(marker[:end-1], "0123456789") != "" {
		return text
	}
	return strings.TrimLeft(text[end:], " \t")
}

func fenceMarker(text string) (marker, rest string) {
	if !strings.HasPrefix(text, "```") && !strings.HasPrefix(text, "~~~") {
		return "", text
	}
	rest = strings.TrimLeft(text, text[:1])
	return text[:len(text)-len(rest)], rest
}
