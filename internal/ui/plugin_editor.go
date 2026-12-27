package ui

import (
	"strings"

	"PushMe/internal/core"
	db "PushMe/internal/models"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pluginEditorPage struct {
	app     *App
	id      int
	win     *mygo.Window
	frame   *windowFrame
	title   *ui.Signal[string]
	content *ui.Signal[string]
	notice  *ui.Signal[string]
	confirm *ui.Signal[bool]
}

func newPluginEditorPage(app *App, id int) *pluginEditorPage {
	p := &pluginEditorPage{
		app:     app,
		id:      id,
		title:   ui.NewSignal(""),
		content: ui.NewSignal(pluginTemplate),
		notice:  ui.NewSignal(""),
		confirm: ui.NewSignal(false),
	}
	if id != 0 {
		pl := app.core.GetPlugin(id)
		if pl.ID != 0 {
			p.title.Set(pl.Title)
			p.content.Set(pl.Content)
		}
	}
	p.frame = newWindowFrame("插件编辑", p.app)
	opts := windowDefaults("插件编辑")
	opts.Content = ui.View(p.frame.wrap(p.view))
	p.win = newRoundedWindow(opts)
	p.frame.attach(p.win)
	return p
}

func (p *pluginEditorPage) pageKey() string          { return "plugin-edit:" + idString(uint(p.id)) }
func (p *pluginEditorPage) pageWindow() *mygo.Window { return p.win }
func (p *pluginEditorPage) cleanup()                 {}
func (p *pluginEditorPage) onEvent(core.Event)       {}

func (p *pluginEditorPage) view() {
	ui.Column().Style(fillStyle, s.Padding(8), s.Gap(8), s.Background(pageColor)).Children(func() {
		ui.TextInput(p.title).Placeholder("插件标题").Label("插件标题").
			Style(s.Width(s.Fill), s.Height(34), s.Padding(5, 8), s.Background(cardColor), s.Radius(3))
		ui.TextArea(p.content).Placeholder("插件代码").Label("插件代码").
			Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(6, 8), s.Background(cardColor), s.Radius(3), s.FontSize(12))
		if msg := p.notice.Get(); msg != "" {
			ui.Text(msg).Style(s.FontSize(11), s.TextColor(dangerColor))
		}
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.Center)).Children(func() {
			ui.Button("保存").Style(s.Grow(1), s.Height(32), s.Background(primaryColor), s.TextColor(s.Hex("#FFFFFF")), s.Radius(3)).OnClick(p.save)
			if p.id > 0 {
				ui.Button("删除").Style(s.Grow(1), s.Height(32), s.Background(secondary), s.TextColor(s.Hex("#FFFFFF")), s.Radius(3)).
					OnClick(func() { p.confirm.Set(true) })
			}
		})
	})
	ui.AlertDialog(p.confirm, "删除确认", "确定删除？",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: func() {
			if p.id > 0 {
				if err := p.app.core.DeletePlugin(p.id); err != nil {
					p.notice.Set("删除失败：" + err.Error())
					return
				}
			}
			p.win.Close()
		}},
	)
}

func (p *pluginEditorPage) save() {
	title := strings.TrimSpace(p.title.Peek())
	if title == "" {
		p.notice.Set("请填写插件标题！")
		return
	}
	// Match the original editor: a new plugin starts disabled.
	pl := db.Plugin{Title: title, Content: p.content.Peek()}
	if p.id > 0 {
		pl = p.app.core.GetPlugin(p.id)
		if pl.ID == 0 {
			p.notice.Set("插件不存在或已删除！")
			return
		}
		pl.Title = title
		pl.Content = p.content.Peek()
	}
	if _, err := p.app.core.SavePlugin(pl); err != nil {
		p.notice.Set("保存失败：" + err.Error())
		return
	}
	p.win.Close()
}
