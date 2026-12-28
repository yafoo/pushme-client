package ui

import (
	"time"

	"PushMe/internal/setting"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	titleBarHeight        = 32
	titleBarButtonWidth   = 46
	titleBarIconSize      = 24
	titleBarIconInset     = 8
	titleBarEnterDuration = 180 * time.Millisecond
	titleBarExitDuration  = 140 * time.Millisecond
)

var (
	titleBarInk         = s.Hex("#FFFFFF")
	titleBarSubtitleInk = s.RGBA(255, 255, 255, 0.82)
	titleBarHover       = s.RGBA(255, 255, 255, 0.16)
	titleBarPressed     = s.RGBA(255, 255, 255, 0.26)
	titleBarCloseHover  = s.Hex("#E81123")
	titleBarCloseActive = s.Hex("#C50F1F")
)

// windowController is the part of a MyGo window the caption bar drives.
// Keeping it behind an interface lets the caption buttons be tested without
// creating a native window.
type windowController interface {
	Minimize()
	ToggleMaximize()
	Close()
	IsMaximized() bool
	OnMaximize(func()) func()
	OnUnmaximize(func()) func()
}

// windowFrame draws the frameless window's own title bar above a page.
// The page keeps its own layout and only has to wrap its view with wrap.
type windowFrame struct {
	title     string
	win       windowController
	maximized *ui.Signal[bool]
	app       *App
}

func newWindowFrame(title string, apps ...*App) *windowFrame {
	f := &windowFrame{title: title, maximized: ui.NewSignal(false)}
	if len(apps) > 0 {
		f.app = apps[0]
	}
	return f
}

// attach connects the frame to the window after that window has been
// created. Maximizing through the system (double-click, Win+Up, snapping)
// must update the restore glyph just as the caption button does.
func (f *windowFrame) attach(win *mygo.Window) {
	f.attachController(win)
}

func (f *windowFrame) attachController(win windowController) {
	f.win = win
	f.maximized.Set(win.IsMaximized())
	win.OnMaximize(func() { f.maximized.Set(true) })
	win.OnUnmaximize(func() { f.maximized.Set(false) })
}

// wrap places the title bar above body. Maximize/unmaximize events repaint
// the caption in place, without rebuilding the page or the caption buttons.
func (f *windowFrame) wrap(body func()) func() {
	return f.wrapPage(body, true)
}

// wrapOverlay leaves the page body under its own floating caption. Pages
// using it must render floatingTitleBar themselves; they must not also draw a
// static caption above the body, or two sets of window buttons will overlap.
func (f *windowFrame) wrapOverlay(body func(), background ...func() s.Color) func() {
	return f.wrapPage(body, false, background...)
}

func (f *windowFrame) wrapPage(body func(), staticCaption bool, background ...func() s.Color) func() {
	return func() {
		ctx := ui.Current()
		applyWindowTheme(ctx, f.app.themePreference())
		if f.app != nil && f.app.themeMode != nil {
			// Watch the preference (not the resolved OS theme) so changing
			// 亮色/暗色/跟随系统 repaints every existing page in place.
			ui.Effect(func() {
				applyWindowTheme(ctx, setting.NormalizeTheme(f.app.themeMode.Get()))
			})
		}
		pageBackground := func() s.Color { return pageColor }
		if len(background) > 0 && background[0] != nil {
			pageBackground = background[0]
		}
		dynamicBackground := func() s.Attr {
			return s.Dynamic(func() s.Attr { return s.Background(pageBackground()) })
		}
		// MyGo's root paints the theme background unless it is styled too.
		// Styling only the page below leaves an opaque backdrop behind a
		// transparent data detail, so the desktop can never show through.
		ctx.Root().Style(dynamicBackground())
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			dynamicBackground(),
		).Children(func() {
			if staticCaption {
				f.titleBar()
			}
			ui.Box().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.MinHeight(0),
				dynamicBackground(),
			).Children(body)
		})
	}
}

func (f *windowFrame) titleBar() {
	f.captionBar(func() string { return f.title }, nil, false)
}

// floatingTitleBar is an overlay rather than part of the page layout. It
// waits completely above the window and slides down over the content while
// the pointer is on the page. On leave it takes no input and slides back up.
func (f *windowFrame) floatingTitleBar(show *ui.Signal[bool], title, date func() string) {
	ui.Show(show, func() {
		f.captionBar(title, date, true)
	})
}

func (f *windowFrame) captionBar(title, date func() string, floating bool) {
	bar := ui.Row().Style(
		s.Width(s.Fill),
		s.Height(titleBarHeight),
		s.NoShrink(true),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Background(primaryColor),
	)
	if floating {
		bar.Style(
			s.Position(s.Absolute),
			s.Top(0),
			s.Left(0),
			s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.18)}),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: titleBarEnterDuration, Ease: ui.EaseOut},
				ExitDuration: titleBarExitDuration,
				ExitEase:     ui.EaseIn,
				Pose:         true,
			}),
			s.Enter(s.Y(-titleBarHeight)),
			s.Exit(s.Y(-titleBarHeight)),
		)
	}
	bar.DragWindow().Children(func() {
		// Keep the brand mark at the leading edge, like a native caption.
		// It is decorative chrome: the row remains a native drag region.
		ui.Image(appLogo).Key("window-icon").Label("应用图标").Style(
			s.Width(titleBarIconSize),
			s.Height(titleBarIconSize),
			s.NoShrink(true),
			s.Margin(0, titleBarIconInset, 0, titleBarIconInset),
		)
		if date == nil {
			ui.Text(title).Style(
				s.Grow(1),
				s.MinWidth(0.01),
				s.MaxLines(1),
				s.NoWrap(true),
				s.FontSize(12),
				s.FontWeight(s.Semibold),
				s.TextColor(titleBarInk),
				s.Padding(0, 12, 0, 0),
			)
		} else {
			ui.Column().Style(
				s.Grow(1),
				s.MinWidth(0.01),
				s.Direction(s.Vertical),
				s.Justify(s.Center),
				s.Padding(0, 12, 0, 0),
				s.Gap(0),
			).Children(func() {
				ui.Text(title).Style(
					s.MaxLines(1),
					s.NoWrap(true),
					s.FontSize(12),
					s.FontWeight(s.Semibold),
					s.LineHeight(1.15),
					s.TextColor(titleBarInk),
				)
				ui.Show(func() bool { return date() != "" }, func() {
					ui.Text(date).Style(
						s.MaxLines(1),
						s.NoWrap(true),
						s.FontSize(9),
						s.LineHeight(1.1),
						s.TextColor(titleBarSubtitleInk),
					)
				})
			})
		}
		// Compact details stay out of the taskbar, so minimizing their
		// floating caption would leave no visible way to bring them back.
		if !floating {
			f.captionButton("window-minimize", "最小化", false, func() {
				if f.win != nil {
					f.win.Minimize()
				}
			}, func(p *ui.Painter, r ui.Rect) {
				drawCaptionGlyph(p, r, captionMinimize, false)
			})
		}
		maximizeLabel := func() string {
			if f.maximized.Get() {
				return "还原"
			}
			return "最大化"
		}
		maxButton := f.captionButton("window-maximize", "最大化", false, func() {
			if f.win != nil {
				f.win.ToggleMaximize()
			}
		}, func(p *ui.Painter, r ui.Rect) {
			drawCaptionGlyph(p, r, captionMaximize, f.maximized.Get())
		}).MaximizeButton()
		maxButton.Label(maximizeLabel).Tooltip(maximizeLabel)
		// Draw callbacks run outside reactive tracking. Keep the glyph
		// subscribed to maximize state and repaint this stable button in
		// place, so hover and focus are not lost when the window is snapped.
		ui.Effect(func() {
			f.maximized.Get()
			maxButton.Repaint()
		})
		f.captionButton("window-close", "关闭", true, func() {
			if f.win != nil {
				f.win.Close()
			}
		}, func(p *ui.Painter, r ui.Rect) {
			drawCaptionGlyph(p, r, captionClose, false)
		})
	})
}

func (f *windowFrame) captionButton(key, label string, close bool, onClick func(), draw func(*ui.Painter, ui.Rect)) ui.Element {
	hover, pressed := titleBarHover, titleBarPressed
	if close {
		hover, pressed = titleBarCloseHover, titleBarCloseActive
	}
	return ui.Box().Key(key).
		Focusable().
		Role(ui.RoleButton).
		Label(label).
		Tooltip(label).
		Style(
			s.Width(titleBarButtonWidth),
			s.Height(titleBarHeight),
			s.NoShrink(true),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Hover(s.Background(hover)),
			s.Pressed(s.Background(pressed)),
			s.FocusVisible(s.Background(titleBarPressed)),
		).
		Draw(draw).
		OnClick(onClick)
}

type captionGlyph uint8

const (
	captionMinimize captionGlyph = iota
	captionMaximize
	captionClose
)

// drawCaptionGlyph paints the small, font-independent line icons used by
// the caption buttons. The centers sit on whole DIPs so horizontal and
// vertical strokes stay crisp at the default scale.
func drawCaptionGlyph(p *ui.Painter, r ui.Rect, glyph captionGlyph, maximized bool) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	switch glyph {
	case captionMinimize:
		p.Line(cx-5, cy, cx+5, cy, 1, titleBarInk)
	case captionMaximize:
		if maximized {
			back := new(ui.Path).
				MoveTo(cx-4, cy-4).
				LineTo(cx-4, cy-6).
				LineTo(cx+6, cy-6).
				LineTo(cx+6, cy+4).
				LineTo(cx+4, cy+4).
				Cap(ui.ButtCap).
				Join(ui.MiterJoin)
			p.StrokePath(back, 1, titleBarInk)
			front := new(ui.Path).
				MoveTo(cx-6, cy-4).
				LineTo(cx+4, cy-4).
				LineTo(cx+4, cy+6).
				LineTo(cx-6, cy+6).
				Close().
				Cap(ui.ButtCap).
				Join(ui.MiterJoin)
			p.StrokePath(front, 1, titleBarInk)
			return
		}
		square := new(ui.Path).
			MoveTo(cx-5, cy-5).
			LineTo(cx+5, cy-5).
			LineTo(cx+5, cy+5).
			LineTo(cx-5, cy+5).
			Close().
			Cap(ui.ButtCap).
			Join(ui.MiterJoin)
		p.StrokePath(square, 1, titleBarInk)
	case captionClose:
		cross := new(ui.Path).
			MoveTo(cx-5, cy-5).
			LineTo(cx+5, cy+5).
			MoveTo(cx+5, cy-5).
			LineTo(cx-5, cy+5).
			Cap(ui.ButtCap)
		p.StrokePath(cross, 1.1, titleBarInk)
	}
}
