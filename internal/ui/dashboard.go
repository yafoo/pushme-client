package ui

import (
	"log"
	"math"
	"slices"
	"time"

	"PushMe/internal/core"
	db "PushMe/internal/models"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type dashboardPage struct {
	app       *App
	win       *mygo.Window
	frame     *windowFrame
	messages  *ui.Signal[[]db.Msg]
	web       map[uint]*mygo.WebView
	pageHover *ui.Signal[bool]
	width     *ui.Signal[int]
}

func newDashboardPage(app *App) *dashboardPage {
	p := &dashboardPage{
		app:       app,
		messages:  ui.NewSignalFunc([]db.Msg(nil), slices.Equal),
		web:       make(map[uint]*mygo.WebView),
		pageHover: ui.NewSignal(false),
		width:     ui.NewSignal(defaultWindowWidth),
	}
	p.frame = newWindowFrame("数据小屏", p.app)
	opts := windowDefaults("数据小屏")
	opts.Content = ui.View(p.frame.wrap(p.view))
	p.win = newRoundedWindow(opts)
	p.frame.attach(p.win)
	p.win.OnResize(func() {
		if width, _ := p.win.ContentSize(); width > 0 && width != p.width.Peek() {
			p.width.Set(width)
		}
	})
	p.refresh()
	return p
}

func (p *dashboardPage) pageKey() string          { return "dashboard" }
func (p *dashboardPage) pageWindow() *mygo.Window { return p.win }

func (p *dashboardPage) destroyWeb() {
	for id, v := range p.web {
		v.Destroy()
		delete(p.web, id)
	}
}

func (p *dashboardPage) updateRendererTheme(mode string) {
	for _, v := range p.web {
		updateRendererTheme(v, mode)
	}
}

func (p *dashboardPage) cleanup() {
	p.destroyWeb()
}

func isDataMessageType(t string) bool {
	switch t {
	case "data", "markdata", "chart", "echarts", "svg", "note":
		return true
	default:
		return false
	}
}

func (p *dashboardPage) onEvent(ev core.Event) {
	if ev.Kind != core.EventMessage {
		return
	}
	if ev.Message.ID == 0 || isDataMessageType(ev.Message.Type) || ev.Message.Type == "" {
		p.refresh()
	}
}

func (p *dashboardPage) refresh() {
	p.destroyWeb()
	list := p.app.core.DataList()
	for _, m := range list {
		if m.Type == "svg" {
			if _, native := nativeSVG(m.Content); native {
				continue
			}
		}
		if m.Type != "echarts" && m.Type != "svg" {
			continue
		}
		v, err := p.win.NewWebView(mygo.WebViewOptions{
			URL:             p.app.rendererURL(m.ID),
			BackgroundColor: richViewBackground,
		})
		if err != nil {
			log.Printf("数据小屏创建 WebView 失败 (#%d): %v", m.ID, err)
			continue
		}
		p.web[m.ID] = v
	}
	p.messages.Set(list)
}

func splitDashboardColumns(list []db.Msg, count int) [][]db.Msg {
	if count < 1 {
		count = 1
	}
	cols := make([][]db.Msg, count)
	heights := make([]int, count)
	for _, m := range list {
		col := 0
		for i := 1; i < count; i++ {
			if heights[i] < heights[col] {
				col = i
			}
		}
		cols[col] = append(cols[col], m)
		h := 110
		switch m.Type {
		case "markdata", "markdown", "note":
			h = 160
		case "chart", "echarts", "svg":
			h = 220
		}
		heights[col] += h
	}
	return cols
}

func dashboardColumnCount(width int) int {
	return max(1, int(math.Round(float64(width)/150)))
}

func (p *dashboardPage) view() {
	ui.Box().Style(pageStyle).OnHover(func(in bool) { setFloatingHover(p.pageHover, in) }).Children(func() {
		ui.ScrollView().Style(fillStyle, s.Padding(8, 8, 80, 8)).Children(func() {
			ui.Dynamic(func() {
				width := defaultWindowWidth
				if p.width != nil {
					width = p.width.Get()
				}
				count := dashboardColumnCount(width)
				cols := splitDashboardColumns(p.messages.Get(), count)
				ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(5)).Children(func() {
					for i := range cols {
						ui.Column().Style(s.Grow(1), s.MinWidth(0.01), s.Gap(8)).Children(func() {
							for _, m := range cols[i] {
								p.card(m)
							}
						})
					}
				})
			})
		})
		ui.Show(p.pageHover, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Right(15), s.Bottom(15), s.Width(42), s.Height(42),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 500 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0))).Children(func() {
				floatingCircle("add", "新建便签", func() { p.app.openNoteEditor(0) })
			})
		})
	})
}

func (p *dashboardPage) card(m db.Msg) {
	style := s.Of(cardStyle, s.Padding(3), s.Gap(3))
	if m.Type == "note" {
		style = s.Of(noteCardStyle, s.Padding(3), s.Gap(3))
	}
	titleColor := titleInk
	dateColor := subtleInk
	if m.Type == "note" {
		titleColor, dateColor = noteInk, noteMutedInk
	}
	ui.Column().Style(style).OnClick(func() { p.app.openMessage(m.ID) }).Children(func() {
		ui.Text(m.Title).Style(s.FontSize(12), s.Padding(3, 0, 0, 0), s.TextAlign(s.Center), s.TextColor(titleColor), s.MaxLines(1), s.NoWrap(true))
		if m.Date != "" {
			ui.Text(m.Date).Style(s.FontSize(8), s.TextAlign(s.Center), s.TextColor(dateColor), s.LineHeight(1.2), s.NoWrap(true))
		}
		p.cardContent(m)
	})
}

func (p *dashboardPage) cardContent(m db.Msg) {
	switch m.Type {
	case "data":
		ui.Text(m.Content).Selectable().Style(dataValueStyle)
	case "markdown", "markdata":
		markdown.View(m.Content, &dashboardMarkdown)
	case "note":
		id := m.ID
		markdown.View(m.Content, dashboardNoteMarkdownOptions(func(line int, checked bool) {
			saveNoteTask(p.app.core, id, line, checked)
		}))
	case "chart":
		nativeChartBlock(m.Content, true)
	case "echarts":
		if v := p.web[m.ID]; v != nil {
			ui.WebView(v).Style(s.Width(s.Fill), s.Height(170), s.Radius(3))
		} else {
			ui.Text("图表渲染不可用").Style(mutedStyle)
		}
	case "svg":
		if doc, ok := nativeSVG(m.Content); ok {
			nativeSVGBlock(doc)
		} else if v := p.web[m.ID]; v != nil {
			ui.WebView(v).Style(s.Width(s.Fill), s.Height(130), s.Radius(3))
		} else {
			ui.Text("SVG 渲染不可用").Style(mutedStyle)
		}
	}
}
