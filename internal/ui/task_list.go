package ui

import (
	"log"

	"PushMe/internal/core"
)

// setMarkdownTask changes the task marker on one source line. MyGo reports
// task clicks by source line, so only that marker is replaced: indentation,
// list syntax and line endings stay exactly as the user wrote them.
func setMarkdownTask(content string, line int, checked bool) (string, bool) {
	if line < 1 {
		return content, false
	}
	start := 0
	for n := 1; ; n++ {
		end := start
		for end < len(content) && content[end] != '\n' && content[end] != '\r' {
			end++
		}
		if n == line {
			for i := start; i+2 < end; i++ {
				if content[i] != '[' || content[i+2] != ']' ||
					(content[i+1] != ' ' && content[i+1] != 'x' && content[i+1] != 'X') {
					continue
				}
				// Checked markers are case-insensitive. If the source already
				// has the requested state, leave its spelling alone too.
				if (checked && (content[i+1] == 'x' || content[i+1] == 'X')) ||
					(!checked && content[i+1] == ' ') {
					return content, false
				}
				mark := "[ ]"
				if checked {
					mark = "[x]"
				}
				return content[:i] + mark + content[i+3:], true
			}
			return content, false
		}
		if end == len(content) {
			return content, false
		}
		if content[end] == '\r' && end+1 < len(content) && content[end+1] == '\n' {
			end += 2
		} else {
			end++
		}
		start = end
	}
}

// saveNoteTask persists the source state the checkbox asked for. The core
// event it publishes is what refreshes every open note view.
func saveNoteTask(c *core.Core, id uint, line int, checked bool) bool {
	m := c.GetMessage(id)
	if m.ID == 0 || m.Type != "note" {
		return false
	}
	content, changed := setMarkdownTask(m.Content, line, checked)
	if !changed {
		return false
	}
	m.Content = content
	if err := c.UpdateMessage(m); err != nil {
		log.Printf("更新便签待办失败 (#%d): %v", id, err)
		return false
	}
	return true
}
