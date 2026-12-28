package ui

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	rand "math/rand/v2"
	"time"

	"PushMe/internal/core"
	db "PushMe/internal/models"
	"PushMe/internal/platform"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/egoist/mygo/ui/markdown"
)

const (
	// Compact details use the same content-size convention as every other
	// window: the visible page starts at 200×200. The transparent native
	// resize frame lies outside that square and does not change its aspect.
	compactDetailContentSize = 200
	compactDetailMinSize     = 32
	compactDetailPadding     = 8
	// Floating actions keep their full size at this content height and
	// shrink proportionally as the detail gets shorter.
	compactDetailScaleHeight   = 300
	compactDetailSizeHintHold  = 700 * time.Millisecond
	compactDetailSizeHintEnter = 100 * time.Millisecond
	compactDetailSizeHintExit  = 120 * time.Millisecond
)

type detailWindowSize struct {
	width  int
	height int
}

var detailMarkdown = markdown.Options{
	PreserveLineBreaks: true,
	LoadImage:          loadMarkdownImage,
}

var noteMarkdown = markdown.Options{
	PreserveLineBreaks: true,
	LoadImage:          loadMarkdownImage,
	Theme:              &markdown.Theme{Text: noteInk, Strong: noteInk, Muted: noteMutedInk, Link: noteLinkInk},
}

// compactMarkdownTheme tightens the typography of Markdown cards in the data
// view. MyGo takes zero theme fields from its defaults, so every field that
// differs from the defaults must be set explicitly. A slightly smaller font
// also gives the native task checkbox a better vertical position against the
// glyphs; ListIndent controls the gap between the checkbox and its label.
func compactMarkdownTheme() *markdown.Theme {
	th := &markdown.Theme{
		FontSize:     13,
		LineHeight:   1.42,
		BlockSpacing: 0.55,
		ItemSpacing:  0.18,
		ListIndent:   1.32,
	}
	for i := range th.Headings {
		th.Headings[i].Top = 1
		th.Headings[i].Bottom = 0.4
	}
	return th
}

var dashboardMarkdown = markdown.Options{
	PreserveLineBreaks: true,
	LoadImage:          loadMarkdownImage,
	Theme:              compactMarkdownTheme(),
}

var dashboardNoteMarkdown = markdown.Options{
	PreserveLineBreaks: true,
	LoadImage:          loadMarkdownImage,
	Theme: func() *markdown.Theme {
		th := compactMarkdownTheme()
		th.Text, th.Strong = noteInk, noteInk
		th.Muted, th.Link = noteMutedInk, noteLinkInk
		return th
	}(),
}

// noteMarkdownOptions gives each note view its own task callback while
// keeping the shared note appearance and image loader.
func noteMarkdownOptions(onTask func(line int, checked bool)) *markdown.Options {
	opts := noteMarkdown
	opts.OnTask = onTask
	return &opts
}

func dashboardNoteMarkdownOptions(onTask func(line int, checked bool)) *markdown.Options {
	opts := dashboardNoteMarkdown
	opts.OnTask = onTask
	return &opts
}

type messagePage struct {
	app        *App
	id         uint
	win        *mygo.Window
	frame      *windowFrame
	msg        *ui.Signal[*db.Msg]
	rich       *ui.Signal[*mygo.WebView]
	web        *mygo.WebView
	confirm    *ui.Signal[bool]
	moreOpen   *ui.Signal[bool]
	background *ui.Signal[detailBackground]
	pageHover  *ui.Signal[bool]
	toolsHover *ui.Signal[bool]
	pinned     *ui.Signal[bool]
	corners    *windowCornerResize
	stopDrag   func()
	// radiusApplier replaces the native region call in layout tests, which
	// have no window handle but still need to verify the live radius update.
	radiusApplier func(int)
	// pinApplier is the equivalent test seam for the native topmost call.
	pinApplier func(bool)
	// geometryReset is the test seam for restoring the default bounds.
	geometryReset func()
	// dataSize follows the visible content box while the native window is
	// resized. The floating dock reads it to scale below the reference height.
	dataSize *ui.Signal[detailWindowSize]
	// sizeHint shows the transient width × height badge in the page center.
	sizeHint        *ui.Signal[bool]
	uiCtx           *ui.Context
	resizeHintTimer func()
}

// needsWebView picks the native renderer whenever the message does not need
// browser features. SVG is native when MyGo can draw the document in full;
// unsupported SVGs fall back to the same sandboxed renderer as ECharts/HTML.
func needsWebView(m *db.Msg) bool {
	if m.Type == "svg" {
		_, native := nativeSVG(m.Content)
		return !native
	}
	return isRichType(m.Type)
}

func newMessagePage(app *App, id uint) *messagePage {
	m := app.core.GetMessage(id)
	state := defaultDataDetailState()
	if isDataMessageType(m.Type) && app.detailStates != nil {
		if saved, ok := app.detailStates.get(id); ok {
			state = saved
		}
	}
	p := &messagePage{
		app:        app,
		id:         id,
		msg:        ui.NewSignal(&m),
		rich:       ui.NewSignal[*mygo.WebView](nil),
		confirm:    ui.NewSignal(false),
		moreOpen:   ui.NewSignal(false),
		background: ui.NewSignal(normalizeDetailBackground(state.Background)),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
		pinned:     ui.NewSignal(state.AlwaysOnTop),
		corners:    newWindowCornerResize(),
		dataSize:   ui.NewSignal(detailWindowSize{width: compactDetailContentSize, height: compactDetailContentSize}),
		sizeHint:   ui.NewSignal(false),
	}
	p.frame = newWindowFrame("消息内容", p.app)
	compact := isDataMessageType(m.Type)
	if compact {
		p.corners.radius = state.Radius
	}
	opts := messageWindowOptionsFor(m, app.homeWidth())
	if compact {
		applyDataDetailOptions(&opts, id, state)
	}
	opts.Content = ui.View(p.content())
	p.win = mygo.NewWindow(opts)
	p.frame.attach(p.win)
	if compact {
		// MyGo keeps the content's proportions while dragging a native corner.
		// The platform hook below exempts straight edges, so they resize the
		// window freely. The bottom-left corner remains a radius drag; the
		// other three diagonal corners keep the square content.
		//
		// Do not derive this ratio from ContentSize() here: before the frame
		// hook is installed MyGo still reports its 16x8 resize padding as
		// missing client area (184x192 for a 200x200 window at 100% scale).
		// The visible page is square once the hook runs.
		p.win.SetAspectRatio(1)
		p.syncDataWindowShape()
		p.win.OnResize(p.handleDataWindowResize)
		p.win.OnMaximize(func() { p.applyWindowCornerRadius(0) })
		p.win.OnUnmaximize(p.syncDataWindowShape)
		if stop, err := platform.InstallWindowCornerRadiusDragWithMinimum(
			p.win.NativeHandle(), p.corners.effectiveRadius, p.setCornerRadius,
			compactDetailMinSize, compactDetailMinSize,
		); err != nil {
			log.Printf("启用消息窗口原生圆角拖动失败: %v", err)
		} else {
			p.stopDrag = stop
		}
	} else {
		installFixedWindowShape(p.win)
	}
	if needsWebView(&m) {
		webOptions := mygo.WebViewOptions{
			URL:             p.app.rendererURL(id),
			BackgroundColor: richViewBackground,
		}
		if compact {
			// The native page behind the WebView paints the selected color.
			// Keep the renderer surface transparent so that color (including
			// the transparent choice) is visible through charts and SVG/HTML.
			webOptions.URL = p.app.detailRendererURL(id)
			webOptions.BackgroundColor = "transparent"
			webOptions.Transparent = true
		}
		v, err := p.win.NewWebView(webOptions)
		if err != nil {
			log.Printf("创建富内容 WebView 失败: %v", err)
		} else {
			p.web = v
			p.rich.Set(v)
		}
	}
	if compact {
		p.saveDetailState(true, true)
	}
	return p
}

func messageWindowOptions(m db.Msg) mygo.WindowOptions {
	return messageWindowOptionsFor(m, compactDetailContentSize)
}

// messageWindowOptionsFor keeps a compact detail no wider than the main
// window, including when the user has narrowed that window. The normal
// 300-DIP main window gives the compact detail its 200-DIP square default.
func messageWindowOptionsFor(m db.Msg, homeWidth int) mygo.WindowOptions {
	opts := windowDefaults("消息内容")
	if isDataMessageType(m.Type) {
		// Width and Height are visible page dimensions. Match a narrower main
		// page, shrinking both axes together so the detail always starts square.
		width := compactDetailContentSize
		if homeWidth > 0 && homeWidth < width {
			width = homeWidth
		}
		if width < 1 {
			width = 1
		}
		opts.Width = width
		opts.Height = width
		// The ordinary window minimum is taller than this square detail, which
		// made a corner drag grow instead of shrink. Compact pages have their
		// own, smaller limit; diagonal resizing still keeps them square.
		opts.MinWidth = compactDetailMinSize
		opts.MinHeight = compactDetailMinSize
		// Data details are transient reading panels: keep them out of the
		// taskbar while leaving ordinary message windows unchanged.
		opts.SkipTaskbar = true
		opts.Transparent = true
		opts.BackgroundColor = "transparent"
	}
	if !isDataMessageType(m.Type) && m.Type == "note" {
		opts.BackgroundColor = "light-dark(" + noteColorLight + ", " + noteColorDark + ")"
	} else if !isDataMessageType(m.Type) {
		opts.BackgroundColor = "light-dark(#ffffff, #24272d)"
	}
	return opts
}

func (a *App) homeWidth() int {
	if a == nil || a.home == nil || a.home.win == nil {
		return 0
	}
	width, _ := a.home.win.ContentSize()
	return width
}

func (p *messagePage) applyWindowCornerRadius(radius int) {
	if p.radiusApplier != nil {
		p.radiusApplier(radius)
		return
	}
	if p.win == nil {
		return
	}
	if err := platform.SetWindowCornerRadius(p.win.NativeHandle(), radius); err != nil {
		log.Printf("设置消息窗口圆角失败: %v", err)
	}
}

// setCornerRadius is called while a native corner is held. Only a change of
// the effective radius rebuilds the region; the window's size, position and
// content are untouched.
func (p *messagePage) setCornerRadius(radius int) {
	if p.corners == nil || !p.corners.setRadius(radius) {
		return
	}
	p.applyWindowCornerRadius(p.corners.effectiveRadius())
	p.saveDetailState(true, false)
}

// syncDataWindowShape applies this window's radius after a restore or an
// initial placement. It records the real content size without announcing it.
func (p *messagePage) syncDataWindowShape() {
	p.updateDataWindowShape(false)
}

// handleDataWindowResize is the native resize callback. It publishes the new
// size immediately so the dock and the center badge follow the drag in real
// time, then keeps the native corner radius in sync.
func (p *messagePage) handleDataWindowResize() {
	p.updateDataWindowShape(true)
}

func (p *messagePage) updateDataWindowShape(showSizeHint bool) {
	if p.win == nil || p.corners == nil {
		return
	}
	width, height := p.win.ContentSize()
	p.recordDataWindowSize(width, height, showSizeHint)
	if p.win.IsMaximized() {
		p.applyWindowCornerRadius(0)
		return
	}
	// Shape the visible content, not the transparent native resize padding
	// around it. At radius zero this gives the same width and edge treatment
	// as a rounded window instead of restoring a separate system shadow.
	before := p.corners.radius
	p.corners.fit(width, height)
	if p.corners.radius != before {
		p.saveDetailState(true, false)
	}
	p.applyWindowCornerRadius(p.corners.effectiveRadius())
}

// recordDataWindowSize publishes a real content-size change. Repeated resize
// events with the same dimensions do not restart the hint's dismissal timer.
func (p *messagePage) recordDataWindowSize(width, height int, showHint bool) {
	if width <= 0 || height <= 0 {
		return
	}
	if p.dataSize == nil {
		p.dataSize = ui.NewSignal(detailWindowSize{})
	}
	size := detailWindowSize{width: width, height: height}
	if p.dataSize.Get() == size {
		return
	}
	p.dataSize.Set(size)
	if showHint {
		p.showDataSizeHint()
	}
}

func (p *messagePage) showDataSizeHint() {
	if p.uiCtx == nil {
		return
	}
	if p.sizeHint == nil {
		p.sizeHint = ui.NewSignal(false)
	}
	if p.resizeHintTimer != nil {
		p.resizeHintTimer()
		p.resizeHintTimer = nil
	}
	p.sizeHint.Set(true)
	p.resizeHintTimer = p.uiCtx.After(compactDetailSizeHintHold, func() {
		p.resizeHintTimer = nil
		p.sizeHint.Set(false)
	})
}

// detailToolsScale returns the factor for the floating actions. Full size is
// kept at and above 300 DIPs; shorter details shrink in direct proportion to
// their content height.
func (p *messagePage) detailToolsScale() float32 {
	if p.dataSize == nil {
		return 1
	}
	height := p.dataSize.Get().height
	if height <= 0 || height >= compactDetailScaleHeight {
		return 1
	}
	return float32(height) / compactDetailScaleHeight
}

func (p *messagePage) setPinned(pinned bool) {
	if p.pinned == nil {
		p.pinned = ui.NewSignal(false)
	}
	p.pinned.Set(pinned)
	if p.pinApplier != nil {
		p.pinApplier(pinned)
	} else if p.win != nil {
		p.win.SetAlwaysOnTop(pinned)
	}
	p.saveDetailState(true, true)
}

// resetDetailState restores a data detail to its first-open appearance:
// default size centered on the screen, default corner radius, and unpinned.
// The window stays open, and the reset defaults become the state remembered
// for the next manual open.
func (p *messagePage) resetDetailState() {
	if p == nil || p.corners == nil {
		return
	}
	p.corners.radius = defaultWindowCornerRadius
	p.corners.limit = compactDetailContentSize / 2
	if p.background == nil {
		p.background = ui.NewSignal(detailBackgroundDefault)
	} else {
		p.background.Set(detailBackgroundDefault)
	}
	p.setPinned(false)
	if p.geometryReset != nil {
		p.geometryReset()
	} else if p.win != nil {
		size := compactDetailContentSize
		if width := p.app.homeWidth(); width > 0 && width < size {
			size = width
		}
		resetDataDetailWindowBounds(p.win, size)
	}
	p.applyWindowCornerRadius(p.corners.effectiveRadius())
	p.saveDetailState(true, true)
}

// dataDetailWindowGeometry is the part of *mygo.Window used to restore a data
// detail's bounds. Keeping it an interface lets the reset test verify which
// sizing operation production code uses.
type dataDetailWindowGeometry interface {
	IsFullScreen() bool
	SetFullScreen(bool)
	IsMaximized() bool
	Unmaximize()
	SetSize(int, int)
	Center()
}

// resetDataDetailWindowBounds restores the visible square size, centered.
//
// The Windows frame hook makes the window rectangle equal to the visible
// page. Use SetSize (the outer/visible size), never SetContentSize here:
// MyGo's SetContentSize adds its captionless resize frame again, so resetting
// a 200x200 detail to content size 200 produces a 216x208 window at 100%.
func resetDataDetailWindowBounds(win dataDetailWindowGeometry, size int) {
	if win.IsFullScreen() {
		win.SetFullScreen(false)
	}
	if win.IsMaximized() {
		win.Unmaximize()
	}
	win.SetSize(size, size)
	win.Center()
}

// saveDetailState snapshots appearance and, for a normal close, marks the
// window closed while keeping its last geometry, radius and pin. Geometry
// itself is written by MyGo's window-state store under dataDetailStateKey.
func (p *messagePage) saveDetailState(open, immediate bool) {
	if p == nil || p.app == nil || p.app.detailStates == nil || p.corners == nil {
		return
	}
	m := p.msg.Peek()
	if m == nil || !isDataMessageType(m.Type) {
		return
	}
	state := dataDetailState{
		Open:   open,
		Radius: p.corners.radius,
	}
	if p.pinned != nil {
		state.AlwaysOnTop = p.pinned.Get()
	}
	state.Background = p.detailBackgroundSelection()
	p.app.detailStates.set(p.id, state, immediate)
}

// onClosed is called for a user close before the native window is destroyed.
// During an application quit OnBeforeQuit has already snapshotted open=true;
// the close events generated by that same quit must not turn them into false.
func (p *messagePage) onClosed() {
	if p == nil || p.app == nil || p.app.detailStates == nil || p.app.quitting.Load() {
		return
	}
	m := p.msg.Peek()
	if m == nil || m.ID == 0 || !isDataMessageType(m.Type) {
		p.app.detailStates.remove(p.id, true)
		return
	}
	if p.app.core != nil {
		current := p.app.core.GetMessage(p.id)
		if current.ID == 0 || !isDataMessageType(current.Type) {
			p.app.detailStates.remove(p.id, true)
			return
		}
	}
	p.saveDetailState(false, true)
}

func (p *messagePage) pageKey() string          { return "message:" + idString(p.id) }
func (p *messagePage) pageWindow() *mygo.Window { return p.win }

// content is the single production entry point for a detail page. Compact
// data pages provide their caption as an overlay inside view; ordinary
// messages keep the frame's static caption above the body.
func (p *messagePage) content() func() {
	if m := p.msg.Peek(); m != nil && isDataMessageType(m.Type) && p.frame != nil {
		return p.frame.wrapOverlay(p.view, p.detailBackgroundColor)
	}
	if p.frame == nil {
		return p.view
	}
	return p.frame.wrap(p.view)
}

func (p *messagePage) cleanup() {
	if p.resizeHintTimer != nil {
		p.resizeHintTimer()
		p.resizeHintTimer = nil
	}
	if p.stopDrag != nil {
		p.stopDrag()
		p.stopDrag = nil
	}
	if p.web != nil {
		p.web.Destroy()
		p.web = nil
	}
}

func (p *messagePage) updateRendererTheme(mode string) {
	updateRendererTheme(p.web, mode)
}

func (p *messagePage) onEvent(ev core.Event) {
	if ev.Kind != core.EventMessage {
		return
	}
	if ev.Message.ID != 0 && ev.Message.ID != p.id {
		return
	}
	m := p.app.core.GetMessage(p.id)
	if m.ID == 0 {
		p.win.Close()
		return
	}
	p.msg.Set(&m)
	if p.web != nil {
		_ = richUpdated.Broadcast(RichPayload{ID: m.ID})
	}
}

func (p *messagePage) view() {
	p.uiCtx = ui.Current()
	m := p.msg.Peek()
	if m == nil {
		return
	}
	bg := cardColor
	titleColor := titleInk
	contentInk := bodyInk
	dateColor := mutedInk
	md := &detailMarkdown
	if m.Type == "note" {
		bg, titleColor, contentInk, dateColor = noteColor, noteInk, noteInk, noteMutedInk
		md = noteMarkdownOptions(func(line int, checked bool) {
			saveNoteTask(p.app.core, p.id, line, checked)
		})
	}
	background := func() s.Attr { return s.Background(bg) }
	if isDataMessageType(m.Type) {
		background = func() s.Attr {
			return s.Dynamic(func() s.Attr { return s.Background(p.detailBackgroundColor()) })
		}
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), background()).OnHover(func(in bool) {
		setFloatingHover(p.pageHover, in)
		if !in {
			setFloatingHover(p.toolsHover, false)
		}
	}).Children(func() {
		if needsWebView(m) {
			padding := s.Padding(0, 8, 6, 8)
			if isDataMessageType(m.Type) {
				padding = s.Padding(compactDetailPadding)
			}
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), padding, s.Gap(0)).Children(func() {
				p.header(titleColor, dateColor)
				ui.Dynamic(func() {
					if v := p.rich.Get(); v != nil {
						ui.WebView(v).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Radius(3))
					} else {
						ui.Text("无法创建网页渲染视图").Style(mutedStyle)
					}
				})
			})
		} else if m.Type == "chart" {
			// A chart needs no article footer or scrolling. Give it a fixed
			// breathing space inside the rounded page, then let its canvas
			// follow whatever rectangle the native resize leaves behind.
			ui.Column().Style(fillStyle, background(), s.Padding(compactDetailPadding),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Dynamic(func() {
					current := p.msg.Get()
					if current != nil && current.Type == "chart" {
						nativeChartBlock(current.Content, false)
					}
				})
			})
		} else {
			padding := s.Padding(0, 8, 80, 8)
			if isDataMessageType(m.Type) {
				padding = s.Padding(compactDetailPadding)
			}
			ui.ScrollView().Style(fillStyle, background()).Children(func() {
				ui.Column().Style(s.Width(s.Fill), padding).Children(func() {
					p.header(titleColor, dateColor)
					// Rebuild only the message body when onEvent publishes a
					// new snapshot. The scroll view and header keep their
					// identity, so a live update does not reset the scroll.
					ui.Dynamic(func() {
						current := p.msg.Get()
						if current == nil {
							return
						}
						switch current.Type {
						case "markdown", "markdata", "note":
							markdown.View(current.Content, md)
						case "data":
							valueStyle := dataValueStyle
							if p.detailBackgroundSelection() != detailBackgroundDefault {
								// Green has little contrast on the warm presets and
								// arbitrary desktop backgrounds; the theme's normal
								// reading ink follows the chosen light/dark surface.
								valueStyle = s.Of(dataValueStyle, s.TextColor(titleInk))
							}
							ui.Text(current.Content).Selectable().Style(valueStyle)
						case "svg":
							if doc, ok := nativeSVG(current.Content); ok {
								nativeSVGBlock(doc)
							}
						default:
							ui.Text(current.Content).Selectable().Style(s.FontSize(14), s.TextColor(contentInk), s.LineHeight(1.5))
						}
					})
				})
			})
		}
		p.floatingTools(m)
		if isDataMessageType(m.Type) && p.frame != nil {
			p.frame.floatingTitleBar(p.pageHover,
				func() string {
					if current := p.msg.Get(); current != nil && current.Title != "" {
						return current.Title
					}
					return p.frame.title
				},
				func() string {
					if current := p.msg.Get(); current != nil {
						return current.Date
					}
					return ""
				},
			)
		}
		p.dataSizeHint(m)
	})
	p.confirmDialog()
	p.moreDialog()
}

// dataSizeHint is a small, non-interactive pill in the exact page center. It
// is shown only while a compact detail's size is actively changing and fades
// away shortly after the last resize event.
func (p *messagePage) dataSizeHint(m *db.Msg) {
	if p.sizeHint == nil || p.dataSize == nil || !isDataMessageType(m.Type) {
		return
	}
	ui.Show(p.sizeHint, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Box().Style(
				s.Padding(4, 8), s.Radius(6), s.Background(s.RGBA(0, 0, 0, 0.68)),
				ui.Animate(&ui.Transition{
					Animation:    ui.Animation{Duration: compactDetailSizeHintEnter, Ease: ui.EaseOut},
					ExitDuration: compactDetailSizeHintExit,
					ExitEase:     ui.EaseIn,
					Opacity:      true,
				}),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).Children(func() {
				ui.Text(func() string {
					size := p.dataSize.Get()
					return fmt.Sprintf("%d × %d", size.width, size.height)
				}).Style(
					s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.2),
					s.TextColor(s.Hex("#FFFFFF")), s.NoWrap(true),
				)
			})
		})
	})
}

func (p *messagePage) header(titleColor, dateColor s.Color) {
	m := p.msg.Peek()
	if isDataMessageType(m.Type) {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5)).Children(func() {
		if color, ok := themeBorderColor(m.Theme); ok {
			ui.Box().Style(s.Width(4), s.Height(18), s.Background(color))
		}
		ui.Text(func() string {
			if current := p.msg.Get(); current != nil {
				return current.Title
			}
			return ""
		}).Style(s.FontSize(16), s.LineHeight(1.4), s.TextColor(titleColor), s.Grow(1), s.MinWidth(0.01))
	})
	ui.Show(func() bool {
		current := p.msg.Get()
		return current != nil && current.Date != ""
	}, func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(10, 0)).Children(func() {
			ui.Text(func() string {
				if current := p.msg.Get(); current != nil {
					return current.Date
				}
				return ""
			}).Style(s.FontSize(12), s.LineHeight(1.4), s.TextColor(dateColor))
		})
	})
}

func (p *messagePage) floatingTools(m *db.Msg) {
	ui.Show(p.pageHover, func() {
		if isDataMessageType(m.Type) {
			// The dock's geometry and its entrance travel are constants of
			// each button. Rebuild this small subtree when the live size
			// factor changes so both the resting slots and the animation
			// poses follow the scaled spacing.
			ui.Dynamic(func() {
				p.floatingToolsAtScale(m, p.detailToolsScale())
			})
			return
		}
		p.floatingToolsAtScale(m, 1)
	})
}

func (p *messagePage) floatingToolsAtScale(m *db.Msg, scale float32) {
	diameter := float32(42) * scale
	iconSize := float32(20) * scale
	right := float32(15) * scale
	bottom := float32(15) * scale
	slot := func(base float32) float32 { return base * scale }
	if m.Type == "note" {
		floatingDockSized(right, bottom, diameter, slot(192), p.toolsHover, func() {
			ui.Show(p.toolsHover, func() {
				floatingCircleSizedAt("more", "更多", slot(150), diameter, iconSize, func() { p.moreOpen.Set(true) }).Key("more")
				floatingCircleSizedAt("edit", "编辑便签", slot(100), diameter, iconSize, func() { p.app.openNoteEditor(m.ID) }).Key("edit")
				floatingCircleSizedAt("refresh", "重置状态", slot(50), diameter, iconSize, p.resetDetailState).Key("reset")
			})
			p.floatingPin(0, diameter, iconSize)
		})
		return
	}
	floatingDockSized(right, bottom, diameter, slot(142), p.toolsHover, func() {
		ui.Show(p.toolsHover, func() {
			floatingCircleSizedAt("more", "更多", slot(100), diameter, iconSize, func() { p.moreOpen.Set(true) }).Key("more")
			floatingCircleSizedAt("refresh", "重置状态", slot(50), diameter, iconSize, p.resetDetailState).Key("reset")
		})
		p.floatingPin(0, diameter, iconSize)
	})
}

// floatingPin is the stateful floating action for always-on-top. The icon
// and accessible label are derived from the same signal as the native window
// flag, so the glyph changes in place without rebuilding the button.
func (p *messagePage) floatingPin(bottom, diameter, iconSize float32) ui.Element {
	icon := func() string {
		if p.pinned != nil && p.pinned.Get() {
			return "pin_filled"
		}
		return "pin"
	}
	label := func() string {
		if p.pinned != nil && p.pinned.Get() {
			return "取消置顶"
		}
		return "置顶"
	}
	return floatingCircleDynamicSizedAt(icon, label, bottom, diameter, iconSize, func() {
		p.setPinned(p.pinned == nil || !p.pinned.Get())
	}).Key("pin")
}

func (p *messagePage) confirmDialog() {
	ui.AlertDialog(p.confirm, "删除确认", "确定删除这条消息？",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: func() {
			p.app.core.DeleteMessage(p.id)
			p.win.Close()
		}},
	)
}

type nativeChartData struct {
	Type  string    `json:"type"`
	Size  uint      `json:"size"`
	List  []float64 `json:"list"`
	Label []string  `json:"label"`
}

// nativeChartBlock renders a chart in its layout box. Detail pages let the
// canvas fill that box, so bar and line charts follow a free resize. The
// dashboard passes square=true to keep its small cards square. Pie charts
// always draw on the largest centered square: stretching them would distort
// the circle, so they use the shorter side instead.
func nativeChartBlock(content string, square bool) {
	var data nativeChartData
	if err := json.Unmarshal([]byte(content), &data); err != nil || len(data.List) == 0 {
		ui.Text(content).Selectable().Style(s.FontSize(14), s.TextColor(titleInk))
		return
	}
	for len(data.Label) < len(data.List) {
		data.Label = append(data.Label, fmt.Sprintf("%d", len(data.Label)+1))
	}
	palette := chartSeriesColors(data)
	chart := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
	if square {
		chart = ui.Box().Style(s.Width(s.Fill), s.AspectRatio(1))
	}
	chart.Label("消息图表").Draw(func(p *ui.Painter, r ui.Rect) {
		drawLegacyChart(p, r, data, palette)
	})
}

// fitChartCanvas centers the largest square that fits a chart's layout box.
// Pie charts cannot be stretched, so their circular canvas is the shorter side
// of a wide or tall box; the surrounding page space stays empty.
func fitChartCanvas(r ui.Rect) ui.Rect {
	side := min(r.W, r.H)
	if side <= 0 {
		return r
	}
	return ui.Rect{
		X: r.X + (r.W-side)/2,
		Y: r.Y + (r.H-side)/2,
		W: side,
		H: side,
	}
}

// The original v4 chart was drawn directly on a square HTML canvas. These
// helpers port its axis selection, scaling, labels, colors and shapes rather
// than using a generic chart theme, so existing chart messages look the same.
func drawLegacyChart(p *ui.Painter, r ui.Rect, data nativeChartData, palette []s.Color) {
	switch data.Type {
	case "bar", "line":
		yAxis := chartYAxis(data.List)
		chartYGrid(p, r, yAxis)
		if data.Type == "bar" {
			chartBars(p, r, yAxis, data.List, palette)
		} else {
			chartLine(p, r, yAxis, data.List)
		}
		chartYLabels(p, r, yAxis)
		chartXLabels(p, r, data.Label)
	case "pie":
		chartPie(p, fitChartCanvas(r), data.List, data.Label, palette)
	}
}

// chartSeriesColors is the chart's equivalent of choosing fillStyle once when
// the old canvas was drawn. Draw callbacks run on every native paint, so
// calling a random generator there recolored every slice as the page scrolled.
// Seed a private generator from the chart data instead: each chart keeps its
// palette across repaints and rebuilds, while different data still gets a
// fresh random-looking set. The first series stays the legacy brand green.
func chartSeriesColors(data nativeChartData) []s.Color {
	colors := make([]s.Color, len(data.List))
	if len(colors) == 0 {
		return colors
	}
	colors[0] = s.Hex("#46bc99")

	h := fnv.New64a()
	_, _ = h.Write([]byte(data.Type))
	var value [8]byte
	for _, v := range data.List {
		binary.LittleEndian.PutUint64(value[:], math.Float64bits(v))
		_, _ = h.Write(value[:])
	}
	seed := h.Sum64()
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	used := map[uint32]bool{0x46bc99: true}
	for i := 1; i < len(colors); i++ {
		var rgb uint32
		for {
			rgb = uint32(rng.IntN(0x1000000))
			if !used[rgb] {
				used[rgb] = true
				break
			}
		}
		colors[i] = s.Hex(fmt.Sprintf("#%06x", rgb))
	}
	return colors
}

func chartValuePow(value float64) (float64, int) {
	pow := 0
	for value >= 40 {
		value /= 10
		pow++
	}
	for value < 4 && value > 0 {
		value *= 10
		pow--
	}
	return value, pow
}

func chartYAxis(datas []float64) []float64 {
	maxValue, minValue := math.Inf(-1), math.Inf(1)
	for _, v := range datas {
		maxValue = math.Max(maxValue, v)
		minValue = math.Min(minValue, v)
	}
	var temp float64
	switch {
	case maxValue > 0 && minValue > 0:
		temp = maxValue
	case maxValue < 0 && minValue < 0:
		temp = -minValue
	case maxValue == 0 && minValue == 0:
		temp = 1
	default:
		temp = maxValue - minValue
	}
	value, pow := chartValuePow(temp)
	steps := []int{1, 2, 3, 5}
	lines := []int{4, 5, 6, 7, 8}
	excluded := map[int]bool{14: true, 16: true, 21: true, 24: true}
	step, line := 1, 5
found:
	for _, candidateStep := range steps {
		for _, candidateLine := range lines {
			if candidateStep*candidateLine >= int(value) {
				step, line = candidateStep, candidateLine
				if !excluded[candidateStep*candidateLine] {
					break found
				}
			}
		}
	}
	stepValue := math.Pow(10, float64(pow)) * float64(step)
	offset := 0.0
	for minValue < offset {
		offset -= stepValue
	}
	list := make([]float64, 0, line+2)
	for line > 0 {
		axis := stepValue * float64(line)
		if pow < 0 {
			factor := math.Pow(10, float64(-pow))
			axis = math.Round(axis*factor) / factor
		}
		list = append(list, axis+offset)
		line--
	}
	list = append(list, offset)
	for list[0] < maxValue {
		list = append([]float64{list[0] + stepValue}, list...)
	}
	return list
}

func chartFontSize(width float32, normal, max float32) float32 {
	size := width / 132 * normal
	if size > max {
		return max
	}
	return size
}

func chartText(p *ui.Painter, x, y float32, text string, size float32, color s.Color, align, baseline string, halo bool) {
	color = p.Theme().Resolve(color)
	attrs := s.Of(s.FontSize(size), s.NoWrap(true), s.LineHeight(1))
	layout := p.ShapeText(text, attrs, 0)
	tx := x
	switch align {
	case "center":
		tx -= layout.Width / 2
	case "end":
		tx -= layout.Width
	}
	ty := y
	switch baseline {
	case "middle":
		ty -= layout.Height / 2
	case "bottom":
		ty -= layout.Height
	}
	if halo {
		haloColor := p.Theme().Resolve(chartHalo)
		for _, d := range [][2]float32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, 1}, {-1, 1}, {1, -1}} {
			p.Text(layout, tx+d[0], ty+d[1], haloColor)
		}
	}
	p.Text(layout, tx, ty, color)
}

func chartYGrid(p *ui.Painter, r ui.Rect, yAxis []float64) {
	total := len(yAxis) - 1
	if total <= 0 {
		return
	}
	dpr := max(p.Scale(), float32(1))
	hp := r.H * dpr
	for i := range yAxis {
		yp := float64(int(float64(i) * float64(hp) / float64(total)))
		if i == 0 {
			yp += 0.5
		} else {
			yp -= 0.5
		}
		y := r.Y + float32(yp)/dpr
		p.Line(r.X, y, r.X+r.W, y, 1/dpr, p.Theme().Resolve(chartGridInk))
	}
}

func chartYLabels(p *ui.Painter, r ui.Rect, yAxis []float64) {
	total := len(yAxis) - 1
	if total <= 0 {
		return
	}
	size := chartFontSize(r.W, 6, 10)
	color := chartMutedInk
	for i, v := range yAxis {
		y := r.Y + r.H - float32(total-i)*r.H/float32(total)
		if i == 0 {
			y++
		}
		baseline := "middle"
		if i == 0 {
			baseline = "top"
		} else if i == total {
			baseline = "bottom"
		}
		chartText(p, r.X, y, fmt.Sprintf("%g", v), size, color, "start", baseline, true)
	}
}

func chartXLabels(p *ui.Painter, r ui.Rect, labels []string) {
	if len(labels) == 0 {
		return
	}
	xWidth := r.W / float32(len(labels))
	size := chartFontSize(r.W, 6, 12)
	color := chartAxisInk
	for i, v := range labels {
		x := r.X + float32(i)*xWidth + xWidth/2
		chartText(p, x, r.Y+r.H-2, v, size, color, "center", "bottom", true)
	}
}

func chartBars(p *ui.Painter, r ui.Rect, yAxis, datas []float64, palette []s.Color) {
	maxAxis, minAxis := yAxis[0], yAxis[0]
	for _, v := range yAxis {
		maxAxis, minAxis = math.Max(maxAxis, v), math.Min(minAxis, v)
	}
	span := maxAxis - minAxis
	if span == 0 {
		return
	}
	xWidth := r.W / float32(len(datas))
	barWidth := xWidth * 0.8
	if barWidth > 30 {
		barWidth = 30
	}
	left := (xWidth - barWidth) / 2
	size := chartFontSize(r.W, 8, 12)

	// A bar's base is the zero value, not the bottom of the axis. They are
	// the same when every value is positive, but a chart with negative values
	// has its zero line above the bottom and bars on both sides of it.
	zeroY := r.Y + r.H - float32((0-minAxis)*float64(r.H)/span)
	if minAxis >= 0 {
		// The bottom grid line is inset by half a device pixel in chartYGrid.
		// Native fills round their edges independently, so using r.Y+r.H here
		// leaves bars up to a physical pixel below that line at fractional
		// display scales. End them at the same snapped boundary as the line.
		dpr := max(p.Scale(), float32(1))
		zeroY = r.Y + float32(math.Floor(float64(r.H*dpr)))/dpr
	}
	for i, value := range datas {
		x := r.X + float32(i)*xWidth + left
		valueY := r.Y + r.H - float32((value-minAxis)*float64(r.H)/span)
		if value == 0 {
			continue
		}
		top, bottom := valueY, zeroY
		if value < 0 {
			top, bottom = zeroY, valueY
		}
		if bottom <= top {
			continue
		}
		p.Fill(ui.Rect{X: x, Y: top, W: barWidth, H: bottom - top}, palette[i], 0)
		xText := r.X + float32(i)*xWidth + xWidth/2
		if value >= 0 {
			yText := valueY - 1
			if yText < r.Y+size {
				yText = r.Y + size
			}
			chartText(p, xText, yText, fmt.Sprintf("%g", value), size, titleInk, "center", "bottom", true)
		} else {
			yText := valueY + 1
			if yText > r.Y+r.H-size {
				yText = r.Y + r.H - size
			}
			chartText(p, xText, yText, fmt.Sprintf("%g", value), size, titleInk, "center", "top", true)
		}
	}
}

func chartLine(p *ui.Painter, r ui.Rect, yAxis, datas []float64) {
	maxAxis, minAxis := yAxis[0], yAxis[0]
	for _, v := range yAxis {
		maxAxis, minAxis = math.Max(maxAxis, v), math.Min(minAxis, v)
	}
	xWidth := r.W / float32(len(datas))
	size := chartFontSize(r.W, 8, 12)
	span := maxAxis - minAxis
	var path ui.Path
	for i, value := range datas {
		x := r.X + float32(i)*xWidth + xWidth/2
		y := r.Y + r.H - float32((value-minAxis)*float64(r.H)/span)
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	lineColor := p.Theme().Resolve(primaryColor)
	p.StrokePath(&path, 2, lineColor)
	for i, value := range datas {
		x := r.X + float32(i)*xWidth + xWidth/2
		y := r.Y + r.H - float32((value-minAxis)*float64(r.H)/span)
		var dot ui.Path
		dot.Circle(x, y, 3)
		p.FillPath(&dot, lineColor)
		if value == 0 {
			continue
		}
		leftValue, rightValue := value, value
		if i > 0 {
			leftValue = datas[i-1]
		}
		if i < len(datas)-1 {
			rightValue = datas[i+1]
		}
		middle := (leftValue + rightValue) / 2
		yText := y - size*0.8
		if value < middle {
			yText = y + size*0.8
		}
		if yText < r.Y+size/2 {
			yText = r.Y + size/2
		} else if yText > r.Y+r.H-size/2 {
			yText = r.Y + r.H - size/2
		}
		chartText(p, x, yText, fmt.Sprintf("%g", value), size, titleInk, "center", "middle", true)
	}
}

func chartPie(p *ui.Painter, r ui.Rect, datas []float64, labels []string, palette []s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	radius := min(r.W, r.H) / 2 * 0.9
	size := chartFontSize(r.W, 8, 12)
	labelSize := chartFontSize(r.W, 6, 12)
	tempAngle := -90.0
	total := 0.0
	for _, v := range datas {
		total += math.Abs(v)
	}
	for i, value := range datas {
		color := p.Theme().Resolve(chartEmpty)
		angle := 360.0 / float64(len(datas))
		if total > 0 {
			color = palette[i]
			angle = math.Abs(value) / total * 360
		}
		start := (tempAngle + 90) * math.Pi / 180
		end := (tempAngle + angle + 90) * math.Pi / 180
		p.FillPath(chart.Sector(cx, cy, 0, radius, chart.Slice{Start: start, End: end}), color)

		txtAngle := tempAngle + angle/2
		txtRad := txtAngle * math.Pi / 180
		xText := cx + float32(math.Cos(txtRad))*radius/1.5
		yText := cy + float32(math.Sin(txtRad))*radius/1.5
		chartText(p, xText, yText, fmt.Sprintf("%g", value), size, titleInk, "center", "middle", true)

		if i < len(labels) && labels[i] != "" {
			space := float32(0.5)
			rotate := txtAngle + 90
			baseline := "bottom"
			if txtAngle > 15 && txtAngle < 165 {
				rotate -= 180
				baseline = "top"
				space = 1.5
			}
			xLabel := cx + float32(math.Cos(txtRad))*(radius+space)
			yLabel := cy + float32(math.Sin(txtRad))*(radius+space)
			// Rotate the label around its own anchor first, then move it
			// to the rim. Transforming in the other order rotates the
			// already-translated label around the chart's top-left corner.
			p.Transform(ui.Rotation(float32(rotate)).Then(ui.Translation(xLabel, yLabel)), func() {
				chartText(p, 0, 0, labels[i], labelSize, titleInk, "center", baseline, true)
			})
		}
		tempAngle += angle
	}
}
