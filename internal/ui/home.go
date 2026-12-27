package ui

import (
	"slices"

	"PushMe/internal/core"
	db "PushMe/internal/models"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type homeWindow struct {
	app        *App
	win        *mygo.Window
	frame      *windowFrame
	ctx        *ui.Context
	messages   *ui.Signal[[]db.Msg]
	hasMore    *ui.Signal[bool]
	pageHover  *ui.Signal[bool]
	toolsHover *ui.Signal[bool]
	page       int
}

func newHomeWindow(app *App) *homeWindow {
	h := &homeWindow{
		app:        app,
		messages:   ui.NewSignalFunc([]db.Msg(nil), slices.Equal),
		hasMore:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
		page:       1,
	}
	h.frame = newWindowFrame("PushMe")
	opts := windowDefaults("PushMe")
	opts.Content = ui.View(h.frame.wrap(h.view))
	h.win = newRoundedWindow(opts)
	h.frame.attach(h.win)
	_ = h.win.SetIcon(logoPNG)
	h.win.OnClose(func(e *mygo.CloseEvent) {
		if app.quitting.Load() {
			return
		}
		e.PreventDefault()
		h.win.Hide()
	})
	h.loadList(true)
	return h
}

func (h *homeWindow) pageKey() string          { return "main" }
func (h *homeWindow) pageWindow() *mygo.Window { return h.win }
func (h *homeWindow) cleanup()                 {}
func (h *homeWindow) refreshCurrent()          { h.loadList(true) }
func (h *homeWindow) onEvent(core.Event)       {}

func (h *homeWindow) loadList(reset bool) {
	if reset {
		h.page = 1
	} else {
		h.page++
	}
	list := h.app.core.MessagesGrouped(h.page, pageSize)
	if reset {
		h.messages.Set(list)
	} else {
		h.messages.Update(func(prev []db.Msg) []db.Msg { return append(prev, list...) })
	}
	h.hasMore.Set(len(list) >= pageSize)
}

func (h *homeWindow) view() {
	h.ctx = ui.Current()
	ui.Box().Style(pageStyle).OnHover(func(in bool) {
		setFloatingHover(h.pageHover, in)
		if !in {
			setFloatingHover(h.toolsHover, false)
		}
	}).Children(func() {
		ui.ScrollView().Style(fillStyle).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 8, 24, 8)).Children(func() {
				ui.Show(func() bool { return len(h.messages.Get()) == 0 }, func() {
					ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 8, 0)).Children(func() {
						ui.Box().Style(cardStyle).Children(func() {
							ui.Text("暂无消息").Style(s.FontSize(12), s.TextAlign(s.Center), s.TextColor(s.Hex("#666666")))
						})
					})
				}, func() {
					ui.For(h.messages, func(m db.Msg) uint { return m.ID }, func(m db.Msg) {
						ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 8, 0)).Children(func() { h.messageRow(m) })
					})
				})
				ui.Show(h.hasMore, func() {
					// The last row already leaves 8px below it and the list
					// reserves 24px for the status bar. 7px here gives a
					// 15px gap on both sides of the button.
					ui.Box().Style(s.Width(s.Fill), s.Padding(7, 0)).Children(func() {
						ui.PrimaryButton("加载更多").Style(s.Width(s.Fill), s.Height(32), s.Background(primaryColor),
							s.TextColor(s.Hex("#FFFFFF")), s.Radius(3)).OnClick(func() { h.loadList(false) })
					})
				})
			})
		})
		h.statusBar()
		h.floatingTools()
	})
	if h.app.updateDialog != nil {
		ui.AlertDialog(h.app.updateDialog, h.app.updateTitle, h.app.updateMessage,
			ui.AlertButton{Label: "取消"},
			ui.AlertButton{Label: "打开下载页", OnClick: func() {
				_ = mygo.Shell.OpenExternal("https://github.com/yafoo/pushme-client/releases")
			}},
		)
	}
}

func (h *homeWindow) messageRow(m db.Msg) {
	ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5)).Children(func() {
		if m.User != "" {
			ui.Column().Style(s.Width(42), s.Align(s.Center), s.Gap(3)).Children(func() {
				ui.Box().OnClick(func() { h.app.openUser(m.User, m.Face) }).Children(func() {
					avatarView(m.User, m.Face, 42)
				})
				ui.Text(m.User).Style(s.FontSize(10), s.LineHeight(1), s.TextAlign(s.Center), s.MaxLines(1), s.NoWrap(true))
			})
		}
		card := s.Of(cardStyle, s.Grow(1), s.MinWidth(0.01))
		if color, ok := themeBorderColor(m.Theme); ok {
			card = s.Of(card, s.BorderWidth(0, 0, 0, 3), s.BorderColor(color))
		}
		ui.Box().Style(card).OnClick(func() { h.app.openMessage(m.ID) }).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Text(m.Title).Style(s.FontSize(14), s.Grow(1), s.MinWidth(0.01), s.MaxLines(1), s.NoWrap(true),
					s.TextColor(titleInk))
				ui.Text(shortDate(m.Date)).Style(s.FontSize(10), s.TextColor(dateInk), s.NoWrap(true))
			})
			if text := previewText(m); text != "" {
				ui.Text(text).Style(s.FontSize(12), s.TextColor(bodyInk), s.LineHeight(1.4), s.MaxLines(2), s.PaddingTop(5))
			}
		})
	})
}

func (h *homeWindow) statusBar() {
	st := h.app.status.Get()
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(16),
		s.Background(s.RGBA(255, 255, 255, 0.6))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(16), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(16)).Children(func() {
			h.statusItem("接口", st.API, primaryColor)
			if st.HostEnabled {
				if st.HostConnected {
					h.statusItem("自建 已连接", true, s.Hex("#1890ff"))
				} else {
					h.statusItem("自建 连接中", false, primaryColor)
				}
			} else {
				h.statusItem("自建", false, primaryColor)
			}
		})
	})
}

func (h *homeWindow) statusItem(label string, on bool, color s.Color) {
	ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4)).Children(func() {
		dot := s.Hex("#CCCCCC")
		if on {
			dot = color
		}
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dot))
		ui.Text(label).Style(s.FontSize(10), s.LineHeight(1), s.TextColor(s.Hex("#666666")))
	})
}

func (h *homeWindow) floatingTools() {
	ui.Show(h.pageHover, func() {
		// 42px buttons with 8px gaps: the two upper slots are at 100px and
		// 50px, the dashboard stays anchored at 0px.
		floatingDock(10, 24, 142, h.toolsHover, func() {
			ui.Show(h.toolsHover, func() {
				floatingCircleAt("refresh", "刷新", 100, func() { h.loadList(true) }).Key("refresh")
				floatingCircleAt("setting", "系统设置", 50, h.app.openSettings).Key("setting")
			})
			floatingCircleAt("dashboard", "数据小屏", 0, h.app.openDashboard).Key("dashboard")
		})
	})
}
