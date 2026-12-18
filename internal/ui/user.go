package ui

import (
	"slices"

	"PushMe/internal/core"
	db "PushMe/internal/models"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type userPage struct {
	app        *App
	user       string
	face       *ui.Signal[string]
	win        *mygo.Window
	messages   *ui.Signal[[]db.Msg]
	count      *ui.Signal[int]
	hasMore    *ui.Signal[bool]
	confirm    *ui.Signal[bool]
	pageHover  *ui.Signal[bool]
	toolsHover *ui.Signal[bool]
	page       int
}

func newUserPage(app *App, user, face string) *userPage {
	p := &userPage{
		app:        app,
		user:       user,
		face:       ui.NewSignal(face),
		messages:   ui.NewSignalFunc([]db.Msg(nil), slices.Equal),
		count:      ui.NewSignal(0),
		hasMore:    ui.NewSignal(false),
		confirm:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
		page:       1,
	}
	opts := windowDefaults(user)
	opts.Content = ui.View(p.view)
	p.win = mygo.NewWindow(opts)
	p.refresh()
	return p
}

func (p *userPage) pageKey() string          { return "user:" + p.user }
func (p *userPage) pageWindow() *mygo.Window { return p.win }
func (p *userPage) cleanup()                 {}

func (p *userPage) onEvent(ev core.Event) {
	if ev.Kind == core.EventMessage {
		p.refresh()
	}
}

func (p *userPage) refresh() {
	p.page = 1
	list := p.app.core.MessagesByUser(p.user, 1, pageSize)
	p.messages.Set(list)
	p.hasMore.Set(len(list) >= pageSize)
	p.count.Set(p.app.core.CountByUser(p.user))
	if len(list) > 0 && list[0].Face != "" {
		p.face.Set(list[0].Face)
	}
}

func (p *userPage) loadMore() {
	p.page++
	list := p.app.core.MessagesByUser(p.user, p.page, pageSize)
	p.messages.Update(func(prev []db.Msg) []db.Msg { return append(prev, list...) })
	p.hasMore.Set(len(list) >= pageSize)
}

func (p *userPage) view() {
	ui.Box().Style(pageStyle).OnHover(func(in bool) {
		p.pageHover.Set(in)
		if !in {
			p.toolsHover.Set(false)
		}
	}).Children(func() {
		ui.ScrollView().Style(fillStyle).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 8, 80, 8)).Children(func() {
				ui.Show(func() bool { return len(p.messages.Get()) == 0 }, func() {
					ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 8, 0)).Children(func() {
						ui.Box().Style(cardStyle).Children(func() {
							ui.Text("暂无消息").Style(s.FontSize(12), s.TextAlign(s.Center), s.TextColor(s.Hex("#666666")))
						})
					})
				}, func() {
					ui.For(p.messages, func(m db.Msg) uint { return m.ID }, func(m db.Msg) {
						ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 8, 0)).Children(func() { p.messageRow(m) })
					})
				})
				ui.Show(p.hasMore, func() {
					ui.Box().Style(s.Width(s.Fill), s.Padding(15, 0)).Children(func() {
						ui.Button("加载更多").Style(s.Width(s.Fill), s.Height(32), s.Background(primaryColor), s.TextColor(s.Hex("#FFFFFF")), s.Radius(3)).
							OnClick(p.loadMore)
					})
				})
			})
		})
		ui.Show(p.pageHover, func() {
			ui.Column().Style(floatingDockStyle(15, 15)).
				OnHover(func(in bool) { p.toolsHover.Set(in) }).Children(func() {
				ui.Show(p.toolsHover, func() {
					floatingCircle("delete", "删除该组全部消息", func() { p.confirm.Set(true) })
					floatingCount(p.count.Get())
				})
				avatarView(p.user, p.face.Get(), 42)
			})
		})
	})
	ui.AlertDialog(p.confirm, "删除确认", "确定删除 \""+p.user+"\" 的全部消息？",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: func() {
			p.app.core.DeleteByUser(p.user)
			p.refresh()
		}},
	)
}

func (p *userPage) messageRow(m db.Msg) {
	card := s.Of(cardStyle, s.Grow(1), s.MinWidth(0.01))
	if color, ok := themeBorderColor(m.Theme); ok {
		card = s.Of(card, s.BorderWidth(0, 0, 0, 3), s.BorderColor(color))
	}
	ui.Box().Style(card).OnClick(func() { p.app.openMessage(m.ID) }).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(m.Title).Style(s.FontSize(14), s.Grow(1), s.MinWidth(0.01), s.MaxLines(1), s.NoWrap(true), s.TextColor(titleInk))
			ui.Text(shortDate(m.Date)).Style(s.FontSize(10), s.TextColor(dateInk), s.NoWrap(true))
		})
		if text := previewText(m); text != "" {
			ui.Text(text).Style(s.FontSize(12), s.TextColor(bodyInk), s.LineHeight(1.4), s.MaxLines(2), s.Padding(5, 0, 0, 0))
		}
	})
}
