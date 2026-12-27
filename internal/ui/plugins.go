package ui

import (
	"log"
	"slices"
	"time"

	"PushMe/internal/core"
	db "PushMe/internal/models"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const pluginTemplate = `/**
* @name 插件名
* @param {Object} msg - 消息对象
* @param {String} msg.title - 标题
* @param {String} msg.content - 内容
* @param {String} msg.date - 时间
* @param {String} msg.type - 类型
* @param {Function} next - 下一个插件
*/
function(msg, next) {
// your code
next();
}`

type pluginsPage struct {
	app        *App
	win        *mygo.Window
	frame      *windowFrame
	plugins    *ui.Signal[[]db.Plugin]
	pageHover  *ui.Signal[bool]
	toolsHover *ui.Signal[bool]
}

func newPluginsPage(app *App) *pluginsPage {
	p := &pluginsPage{
		app:        app,
		plugins:    ui.NewSignalFunc([]db.Plugin(nil), slices.Equal),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	p.frame = newWindowFrame("消息插件")
	opts := windowDefaults("消息插件")
	opts.Content = ui.View(p.frame.wrap(p.view))
	p.win = newRoundedWindow(opts)
	p.frame.attach(p.win)
	p.refresh()
	return p
}

func (p *pluginsPage) pageKey() string          { return "plugins" }
func (p *pluginsPage) pageWindow() *mygo.Window { return p.win }
func (p *pluginsPage) cleanup()                 {}

func (p *pluginsPage) onEvent(ev core.Event) {
	if ev.Kind == core.EventPlugins {
		p.refresh()
	}
}

func (p *pluginsPage) refresh() {
	p.plugins.Set(p.app.core.Plugins())
}

func (p *pluginsPage) view() {
	ui.Box().Style(pageStyle).OnHover(func(in bool) {
		setFloatingHover(p.pageHover, in)
		if !in {
			setFloatingHover(p.toolsHover, false)
		}
	}).Children(func() {
		ui.ScrollView().Style(fillStyle).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 8, 80, 8)).Children(func() {
				ui.Dynamic(func() {
					list := p.plugins.Get()
					for i, pl := range list {
						ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 8, 0)).Children(func() {
							p.pluginCard(pl, i, len(list))
						})
					}
				})
			})
		})
		ui.Show(p.pageHover, func() {
			ui.Column().Style(floatingDockStyle(15, 15)).Children(func() {
				floatingCircle("add", "新建插件", func() { p.app.openPluginEditor(0) })
			})
		})
	})
}

func (p *pluginsPage) pluginCard(pl db.Plugin, index, count int) {
	ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
		s.Padding(1), s.Background(cardColor), s.Radius(3),
		s.Shadow(s.BoxShadow{X: 1, Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.10)})).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0.01), s.Height(36), s.Padding(0, 0, 0, 8), s.Justify(s.Center)).
			OnClick(func() { p.app.openPluginEditor(pl.ID) }).Children(func() {
			ui.Text(pl.Title).Style(s.FontSize(14), s.LineHeight(1.4), s.TextColor(s.Hex("#333333")), s.MaxLines(1), s.NoWrap(true))
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.LineHeight(1)).Children(func() {
			p.actionIcon("arrow_up", "上移插件", index == 0, func() {
				if index == 0 {
					return
				}
				p.swap(pl, p.plugins.Peek()[index-1])
			})
			p.actionIcon("arrow_down", "下移插件", index == count-1, func() {
				if index == count-1 {
					return
				}
				p.swap(pl, p.plugins.Peek()[index+1])
			})
			on := pl.State == 1
			icon := "unchecked_gray"
			if on {
				icon = "checked_green"
			}
			p.actionImage(icon, "启用或停用插件", func() {
				next := pl
				if next.State == 1 {
					next.State = 0
				} else {
					next.State = 1
				}
				if _, err := p.app.core.SavePlugin(next); err != nil {
					log.Printf("切换插件状态失败: %v", err)
				}
				p.refresh()
			})
		})
	})
}

func (p *pluginsPage) actionIcon(base, label string, disabled bool, onClick func()) {
	icon := base + "_green"
	if disabled {
		icon = base + "_gray"
	}
	p.actionImage(icon, label, func() {
		if !disabled {
			onClick()
		}
	})
}

func (p *pluginsPage) actionImage(icon, label string, onClick func()) {
	ui.Box().Focusable().Role(ui.RoleButton).Label(label).Tooltip(label).
		Style(s.Width(34), s.Height(34), s.Radius(17), s.Align(s.Center), s.Justify(s.Center),
			s.Hover(s.Background(s.Hex("#f5f5f5"))),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})).
		OnClick(onClick).Children(func() {
		ui.Image(func() ui.ImageSource { return nativeIcon(icon) }).Style(s.Width(20), s.Height(20))
	})
}

func (p *pluginsPage) swap(first, second db.Plugin) {
	if err := p.app.core.SwapPlugins(first, second); err != nil {
		log.Printf("调整插件顺序失败: %v", err)
	}
	p.refresh()
}
