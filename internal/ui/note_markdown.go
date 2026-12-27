package ui

import (
	"regexp"
	"strings"
	"unicode"
)

// noteMarkdownCommand is one of the actions in the note editor's toolbar.
// The names and order mirror the Android note editor's MarkdownToolbar.
type noteMarkdownCommand uint8

const (
	noteMarkdownHeading noteMarkdownCommand = iota
	noteMarkdownBold
	noteMarkdownItalic
	noteMarkdownStrikethrough
	noteMarkdownLink
	noteMarkdownCode
	noteMarkdownQuote
	noteMarkdownList
)

type noteMarkdownTool struct {
	command noteMarkdownCommand
	name    string
	label   string
	icon    string
}

var noteMarkdownTools = [...]noteMarkdownTool{
	{noteMarkdownHeading, "heading", "标题", "note_heading"},
	{noteMarkdownBold, "bold", "加粗", "note_bold"},
	{noteMarkdownItalic, "italic", "斜体", "note_italic"},
	{noteMarkdownStrikethrough, "strikethrough", "删除线", "note_strikethrough"},
	{noteMarkdownLink, "link", "链接", "note_link"},
	{noteMarkdownCode, "code", "代码", "note_code"},
	{noteMarkdownQuote, "quote", "引用", "note_quote"},
	{noteMarkdownList, "list", "列表", "note_list"},
}

var (
	noteOrderedListLine   = regexp.MustCompile(`^[0-9]+\.(?:\s.*)?$`)
	noteOrderedListPrefix = regexp.MustCompile(`^([0-9]+\.\s?)(.*)$`)
)

// applyNoteMarkdown applies a toolbar action to a rune-addressed selection,
// returning the new text and the selection the editor should show. The
// transformations and their resulting selections follow the Android
// MarkdownToolbar so both editors produce the same Markdown.
func applyNoteMarkdown(text string, start, end int, command noteMarkdownCommand) (string, int, int) {
	runes := []rune(text)
	n := len(runes)
	start = max(0, min(start, n))
	end = max(0, min(end, n))
	if start > end {
		start, end = end, start
	}

	var result string
	var nextStart, nextEnd int
	switch command {
	case noteMarkdownHeading:
		result, nextStart, nextEnd = toggleNoteHeading(runes, start)
	case noteMarkdownBold:
		result, nextStart, nextEnd = toggleNoteWrapper(runes, start, end, "**", "**文本**", "文本")
	case noteMarkdownItalic:
		result, nextStart, nextEnd = toggleNoteWrapper(runes, start, end, "*", "*文本*", "文本")
	case noteMarkdownStrikethrough:
		result, nextStart, nextEnd = toggleNoteWrapper(runes, start, end, "~~", "~~文本~~", "文本")
	case noteMarkdownLink:
		result, nextStart, nextEnd = insertNoteLink(runes, start, end)
	case noteMarkdownCode:
		result, nextStart, nextEnd = toggleNoteCode(runes, start, end)
	case noteMarkdownQuote:
		result, nextStart, nextEnd = toggleNoteQuote(runes, start)
	case noteMarkdownList:
		result, nextStart, nextEnd = toggleNoteList(runes, start)
	default:
		return text, start, end
	}
	n = len([]rune(result))
	nextStart = max(0, min(nextStart, n))
	nextEnd = max(0, min(nextEnd, n))
	return result, nextStart, nextEnd
}

// noteLineBounds returns the rune range of the line containing pos, excluding
// its newline. A position just after a newline belongs to the following line.
func noteLineBounds(runes []rune, pos int) (int, int) {
	lineStart := pos
	for lineStart > 0 && runes[lineStart-1] != '\n' {
		lineStart--
	}
	lineEnd := pos
	for lineEnd < len(runes) && runes[lineEnd] != '\n' {
		lineEnd++
	}
	return lineStart, lineEnd
}

func replaceNoteLine(runes []rune, lineStart, lineEnd int, line []rune) []rune {
	result := make([]rune, 0, len(runes)-(lineEnd-lineStart)+len(line))
	result = append(result, runes[:lineStart]...)
	result = append(result, line...)
	result = append(result, runes[lineEnd:]...)
	return result
}

func toggleNoteHeading(runes []rune, cursor int) (string, int, int) {
	lineStart, lineEnd := noteLineBounds(runes, cursor)
	line := runes[lineStart:lineEnd]
	hashes := 0
	for hashes < len(line) && line[hashes] == '#' {
		hashes++
	}
	level := hashes + 1
	if hashes == 0 {
		level = 1
	} else if hashes >= 6 {
		level = 0
	}
	content := line[hashes:]
	for len(content) > 0 && unicode.IsSpace(content[0]) {
		content = content[1:]
	}
	var newLine []rune
	if level > 0 {
		newLine = append([]rune(strings.Repeat("#", level)+" "), content...)
	} else {
		newLine = append([]rune(nil), content...)
	}
	result := replaceNoteLine(runes, lineStart, lineEnd, newLine)
	caret := lineStart + len(newLine)
	return string(result), caret, caret
}

func toggleNoteWrapper(runes []rune, start, end int, marker, placeholder, placeholderText string) (string, int, int) {
	markerRunes := []rune(marker)
	markerLen := len(markerRunes)
	if start == end {
		placeholderRunes := []rune(placeholder)
		result := make([]rune, 0, len(runes)+len(placeholderRunes))
		result = append(result, runes[:start]...)
		result = append(result, placeholderRunes...)
		result = append(result, runes[end:]...)
		selected := start + markerLen
		return string(result), selected, selected + len([]rune(placeholderText))
	}

	before := start >= markerLen && string(runes[start-markerLen:start]) == marker
	after := end+markerLen <= len(runes) && string(runes[end:end+markerLen]) == marker
	if before && after {
		result := make([]rune, 0, len(runes)-2*markerLen)
		result = append(result, runes[:start-markerLen]...)
		result = append(result, runes[start:end]...)
		result = append(result, runes[end+markerLen:]...)
		return string(result), start - markerLen, end - markerLen
	}

	result := make([]rune, 0, len(runes)+2*markerLen)
	result = append(result, runes[:start]...)
	result = append(result, markerRunes...)
	result = append(result, runes[start:end]...)
	result = append(result, markerRunes...)
	result = append(result, runes[end:]...)
	return string(result), start + markerLen, end + markerLen
}

func insertNoteLink(runes []rune, start, end int) (string, int, int) {
	insert := []rune("[链接文本](URL)")
	if start != end {
		insert = []rune("[" + string(runes[start:end]) + "](URL)")
	}
	open := 0
	for i := len(insert) - 1; i >= 0; i-- {
		if insert[i] == '(' {
			open = i
			break
		}
	}
	result := make([]rune, 0, len(runes)-(end-start)+len(insert))
	result = append(result, runes[:start]...)
	result = append(result, insert...)
	result = append(result, runes[end:]...)
	urlStart := start + open + 1
	return string(result), urlStart, urlStart + len([]rune("URL"))
}

func toggleNoteCode(runes []rune, start, end int) (string, int, int) {
	if start == end {
		placeholder := []rune("`代码`")
		result := make([]rune, 0, len(runes)+len(placeholder))
		result = append(result, runes[:start]...)
		result = append(result, placeholder...)
		result = append(result, runes[end:]...)
		return string(result), start + 1, start + 3
	}

	selected := runes[start:end]
	if start >= 4 && end+4 <= len(runes) &&
		string(runes[start-4:start]) == "```\n" && string(runes[end:end+4]) == "\n```" {
		result := make([]rune, 0, len(runes)-8)
		result = append(result, runes[:start-4]...)
		result = append(result, selected...)
		result = append(result, runes[end+4:]...)
		return string(result), start - 4, end - 4
	}

	if start >= 1 && end+1 <= len(runes) && runes[start-1] == '`' && runes[end] == '`' {
		result := make([]rune, 0, len(runes)+6)
		result = append(result, runes[:start-1]...)
		result = append(result, []rune("```\n")...)
		result = append(result, selected...)
		result = append(result, []rune("\n```")...)
		result = append(result, runes[end+1:]...)
		return string(result), start + 3, end + 3
	}

	result := make([]rune, 0, len(runes)+2)
	result = append(result, runes[:start]...)
	result = append(result, '`')
	result = append(result, selected...)
	result = append(result, '`')
	result = append(result, runes[end:]...)
	return string(result), start + 1, end + 1
}

func toggleNoteQuote(runes []rune, cursor int) (string, int, int) {
	lineStart, lineEnd := noteLineBounds(runes, cursor)
	line := runes[lineStart:lineEnd]
	var newLine []rune
	switch {
	case len(line) >= 2 && string(line[:2]) == "> ":
		newLine = line[2:]
	case len(line) >= 1 && line[0] == '>':
		newLine = line[1:]
	default:
		newLine = append([]rune{'>', ' '}, line...)
	}
	result := replaceNoteLine(runes, lineStart, lineEnd, newLine)
	caret := lineStart + len(newLine)
	return string(result), caret, caret
}

func toggleNoteList(runes []rune, cursor int) (string, int, int) {
	lineStart, lineEnd := noteLineBounds(runes, cursor)
	line := string(runes[lineStart:lineEnd])
	var newLine []rune
	prefixLen := 0
	switch {
	case strings.HasPrefix(line, "- [ ] "):
		newLine = []rune(line[len("- [ ] "):])
	case strings.HasPrefix(line, "- [ ]"):
		newLine = []rune{}
	case strings.HasPrefix(line, "- "):
		newLine = []rune("1. " + line[len("- "):])
		prefixLen = len("1. ")
	case noteOrderedListLine.MatchString(line):
		if match := noteOrderedListPrefix.FindStringSubmatch(line); match != nil {
			newLine = []rune("- [ ] " + match[2])
			prefixLen = len("- [ ] ")
		} else {
			newLine = []rune(line)
		}
	default:
		newLine = []rune("- " + line)
		prefixLen = len("- ")
	}
	result := replaceNoteLine(runes, lineStart, lineEnd, newLine)
	caret := lineStart + prefixLen
	return string(result), caret, caret
}
