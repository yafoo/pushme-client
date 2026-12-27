package ui

import (
	"time"

	"PushMe/internal/core"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type noteEditorPage struct {
	app     *App
	id      uint
	win     *mygo.Window
	frame   *windowFrame
	title   *ui.Signal[string]
	content *ui.Signal[string]
	notice  *ui.Signal[string]
	confirm *ui.Signal[bool]
	editor  *ui.TextAreaElement
}

func newNoteEditorPage(app *App, id uint) *noteEditorPage {
	p := &noteEditorPage{
		app:     app,
		id:      id,
		title:   ui.NewSignal(""),
		content: ui.NewSignal(""),
		notice:  ui.NewSignal(""),
		confirm: ui.NewSignal(false),
	}
	if id != 0 {
		m := app.core.GetMessage(id)
		p.title.Set(m.Title)
		p.content.Set(m.Content)
	}
	title := "新建便签"
	if id != 0 {
		title = "编辑便签"
	}
	p.frame = newWindowFrame(title, p.app)
	opts := windowDefaults(title)
	opts.Content = ui.View(p.frame.wrap(p.view))
	p.win = newRoundedWindow(opts)
	p.frame.attach(p.win)
	return p
}

func (p *noteEditorPage) pageKey() string          { return "note:" + idString(p.id) }
func (p *noteEditorPage) pageWindow() *mygo.Window { return p.win }
func (p *noteEditorPage) cleanup()                 {}
func (p *noteEditorPage) onEvent(core.Event)       {}

func (p *noteEditorPage) view() {
	ui.Column().Style(fillStyle, s.Padding(8), s.Gap(8), s.Background(pageColor)).Children(func() {
		// Keep the toolbar flush against the title and content fields. Other
		// sections of the page keep the regular 8-DIP gap.
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(0)).Children(func() {
			ui.TextInput(p.title).Placeholder("标题").Label("标题").Style(s.Width(s.Fill), s.Height(34), s.Padding(5, 8),
				s.Background(cardColor), s.Radius(3), s.TextColor(noteInk))
			p.noteToolbar()
			editor := ui.TextArea(p.content)
			editor.Placeholder("内容（支持 Markdown 格式）").Label("内容")
			editor.Style(s.Grow(1), s.MinHeight(180), s.Padding(5, 8), s.Background(cardColor), s.Radius(3), s.TextColor(noteInk))
			p.editor = editor
		})
		if p.notice.Get() != "" {
			ui.Text(p.notice.Get()).Style(s.FontSize(12), s.TextColor(dangerColor))
		}
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8)).Children(func() {
			ui.Button("保存").Style(s.Grow(1), s.Height(32), s.Background(primaryColor), s.TextColor(s.Hex("#FFFFFF")), s.Radius(3)).
				OnClick(p.save)
			if p.id != 0 {
				ui.Button("删除").Style(s.Grow(1), s.Height(32), s.Background(secondary), s.TextColor(s.Hex("#FFFFFF")), s.Radius(3)).
					OnClick(func() { p.confirm.Set(true) })
			}
		})
	})
	ui.AlertDialog(p.confirm, "删除确认", "确定删除此便签？",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: func() {
			p.app.core.DeleteMessage(p.id)
			p.win.Close()
		}},
	)
}

func (p *noteEditorPage) save() {
	title := p.title.Peek()
	content := p.content.Peek()
	if title == "" && content == "" {
		p.notice.Set("标题和内容不能同时为空！")
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	if p.id == 0 {
		_, err := p.app.core.AddNote(title, content, now)
		if err != nil {
			p.notice.Set("添加失败：" + err.Error())
			return
		}
		p.win.Close()
		return
	}
	m := p.app.core.GetMessage(p.id)
	if m.ID == 0 {
		p.notice.Set("便签不存在或已删除！")
		return
	}
	m.Title, m.Content, m.Date = title, content, now
	if err := p.app.core.UpdateMessage(m); err != nil {
		p.notice.Set("保存失败：" + err.Error())
		return
	}
	p.win.Close()
}
