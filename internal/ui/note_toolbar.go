package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	noteToolbarButtonSize = 40
	noteToolbarIconSize   = 22
	noteToolbarGap        = 2
)

var (
	noteToolbarHover   = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))
	noteToolbarPressed = s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.14))
	noteToolbarIcons   = mustParseNoteToolbarIcons()
)

// mustParseNoteToolbarIcons reads the desktop copies of the eight Material
// Symbols drawables used by the Android note toolbar. MyGo's Icon tints the
// vector paths with the editor's text colour, so one asset works in both
// appearances.
func mustParseNoteToolbarIcons() map[noteMarkdownCommand]*ui.SVG {
	icons := make(map[noteMarkdownCommand]*ui.SVG, len(noteMarkdownTools))
	for _, tool := range noteMarkdownTools {
		data, err := iconFS.ReadFile("assets/icons/" + tool.icon + ".svg")
		if err != nil {
			panic(fmt.Sprintf("read note toolbar icon %q: %v", tool.icon, err))
		}
		doc, err := ui.ParseSVG(data)
		if err != nil {
			panic(fmt.Sprintf("parse note toolbar icon %q: %v", tool.icon, err))
		}
		if unsupported := doc.Unsupported(); len(unsupported) > 0 {
			panic(fmt.Sprintf("parse note toolbar icon %q: unsupported SVG features: %v", tool.icon, unsupported))
		}
		icons[tool.command] = doc
	}
	return icons
}

// noteToolbar mirrors Android's MarkdownToolbar: one row, eight 40-DIP
// targets with 22-DIP icons and 2-DIP gaps. The buttons share the available
// width equally up to 40 DIPs so all eight stay visible at the window's
// minimum width.
func (p *noteEditorPage) noteToolbar() {
	ui.Row().Key("note-toolbar").Style(
		s.Width(s.Fill),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(noteToolbarGap),
	).Children(func() {
		for _, tool := range noteMarkdownTools {
			tool := tool
			ui.Box().Key("note-toolbar-"+tool.name).
				Focusable().
				KeepFocus().
				Role(ui.RoleButton).
				Label(tool.label).
				Tooltip(tool.label).
				Style(
					s.Height(noteToolbarButtonSize),
					s.Basis(0),
					s.Grow(1),
					s.MaxWidth(noteToolbarButtonSize),
					s.Radius(noteToolbarButtonSize/2),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Hover(s.Background(noteToolbarHover)),
					s.Pressed(s.Background(noteToolbarPressed)),
					s.FocusVisible(s.Background(noteToolbarPressed)),
				).
				OnClick(func() { p.applyNoteMarkdown(tool.command) }).
				Children(func() {
					ui.Icon(noteToolbarIcons[tool.command]).Style(
						s.Width(noteToolbarIconSize),
						s.Height(noteToolbarIconSize),
						s.TextColor(titleInk),
					)
				})
		}
	})
}

func (p *noteEditorPage) applyNoteMarkdown(command noteMarkdownCommand) {
	if p.editor == nil {
		return
	}
	start, end := p.editor.TextSelection()
	text := p.content.Peek()
	updated, nextStart, nextEnd := applyNoteMarkdown(text, start, end, command)
	if updated != text {
		p.editor.ReplaceText(0, len([]rune(text)), updated)
	}
	p.editor.SetTextSelection(nextStart, nextEnd)
	p.editor.Focus()
}
