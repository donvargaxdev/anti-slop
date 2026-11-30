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
	var fence string
	var inComment bool
	for line := range strings.Lines(string(file.Content)) {
		if !inComment {
			text := strings.TrimLeft(line, " ")
			if len(line)-len(text) >= 4 || strings.HasPrefix(text, "\t") {
				continue
			}
			marker, rest := fenceMarker(text)
			if fence != "" {
				if strings.HasPrefix(marker, fence) && strings.TrimSpace(rest) == "" {
					fence = ""
				}
				continue
			}
			if marker != "" && (marker[0] == '~' || !strings.Contains(rest, "`")) {
				fence = marker
				continue
			}
		}
		line = strings.TrimSpace(visibleDecisionText(line, &inComment))
		if strings.HasPrefix(line, "#") {
			heading := strings.TrimLeft(line, "#")
			level := len(line) - len(heading)
			for section, sectionLevel := range activeSections {
				if level <= sectionLevel {
					delete(activeSections, section)
				}
			}
			section := strings.TrimSpace(heading)
			withoutHashes := strings.TrimRight(section, "#")
			if title := strings.TrimRight(withoutHashes, " \t"); title != withoutHashes {
				section = title
			}
			if section == candidates || section == rationale {
				activeSections[section] = level
			}
			continue
		}
		if strings.ContainsFunc(line, unicode.IsLetter) {
			for section := range activeSections {
				sectionsWithText[section] = true
			}
		}
	}
	return sectionsWithText[candidates] && sectionsWithText[rationale]
}

func visibleDecisionText(line string, inComment *bool) string {
	var visible strings.Builder
	for {
		if *inComment {
			_, rest, closed := strings.Cut(line, "-->")
			if !closed {
				return visible.String()
			}
			*inComment = false
			line = rest
		}
		start := strings.IndexAny(line, "`<\\")
		if start < 0 {
			visible.WriteString(line)
			return visible.String()
		}
		visible.WriteString(line[:start])
		line = line[start:]
		switch {
		case line[0] == '`':
			rest := afterInlineCode(line)
			visible.WriteString(line[:len(line)-len(rest)])
			line = rest
		case strings.HasPrefix(line, "<!--"):
			visible.WriteByte(' ')
			*inComment = true
			line = line[len("<!--"):]
		case strings.HasPrefix(line, "\\`"), strings.HasPrefix(line, "\\\\"):
			visible.WriteString(line[:2])
			line = line[2:]
		default:
			visible.WriteByte(line[0])
			line = line[1:]
		}
	}
}

func afterInlineCode(line string) string {
	afterOpening := strings.TrimLeft(line, "`")
	width := len(line) - len(afterOpening)
	for rest := afterOpening; ; {
		start := strings.IndexByte(rest, '`')
		if start < 0 {
			return afterOpening
		}
		closing := rest[start:]
		rest = strings.TrimLeft(closing, "`")
		if len(closing)-len(rest) == width {
			return rest
		}
	}
}

func fenceMarker(text string) (marker, rest string) {
	if !strings.HasPrefix(text, "```") && !strings.HasPrefix(text, "~~~") {
		return "", text
	}
	rest = strings.TrimLeft(text, text[:1])
	return text[:len(text)-len(rest)], rest
}
