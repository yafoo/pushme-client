package ui

import (
	"image"
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type fakeCaptionWindow struct {
	minimized, toggles, closes int
	maximized                  bool
	onMaximize                 func()
	onUnmaximize               func()
}

func (w *fakeCaptionWindow) Minimize() { w.minimized++ }

func (w *fakeCaptionWindow) ToggleMaximize() {
	w.toggles++
	w.setMaximized(!w.maximized)
}

func (w *fakeCaptionWindow) Close() { w.closes++ }

func (w *fakeCaptionWindow) IsMaximized() bool { return w.maximized }

func (w *fakeCaptionWindow) OnMaximize(fn func()) func() {
	w.onMaximize = fn
	return func() { w.onMaximize = nil }
}

func (w *fakeCaptionWindow) OnUnmaximize(fn func()) func() {
	w.onUnmaximize = fn
	return func() { w.onUnmaximize = nil }
}

func (w *fakeCaptionWindow) setMaximized(maximized bool) {
	if w.maximized == maximized {
		return
	}
	w.maximized = maximized
	if maximized {
		if w.onMaximize != nil {
			w.onMaximize()
		}
	} else if w.onUnmaximize != nil {
		w.onUnmaximize()
	}
}

func pixelAt(t *testing.T, img *image.RGBA, x, y int) color.NRGBA {
	t.Helper()
	if !image.Pt(x, y).In(img.Bounds()) {
		t.Fatalf("pixel (%d,%d) is outside %v", x, y, img.Bounds())
	}
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

func solid(c s.Color) color.NRGBA {
	c = appLightTheme().Resolve(c)
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func TestFramelessCaptionBarLayoutAndWindowControls(t *testing.T) {
	const bodyInk = "#123456"
	bodyColor := s.Hex(bodyInk)
	frame := newWindowFrame("系统设置")
	win := &fakeCaptionWindow{}
	frame.attachController(win)

	bodyHover := false
	body := func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(bodyColor),
			s.Align(s.Center),
			s.Justify(s.Center),
		).OnHover(func(in bool) {
			bodyHover = in
		}).Children(func() {
			ui.Text("页面内容").Style(s.FontSize(16), s.TextColor(s.Hex("#FFFFFF")))
		})
	}
	tt := ui.NewTester(frame.wrap(body), defaultWindowWidth, defaultWindowHeight)
	uiShot(t, tt, "titlebar")

	if !tt.HasText("系统设置") || !tt.HasText("页面内容") {
		t.Fatalf("framed window texts = %q, want title and page content", tt.Texts())
	}
	img := tt.Image()
	if got := pixelAt(t, img, 4, 4); got != solid(primaryColor) {
		t.Fatalf("title bar background = %#v, want %#v", got, solid(primaryColor))
	}
	if got := pixelAt(t, img, 4, titleBarHeight-1); got != solid(primaryColor) {
		t.Fatalf("last title bar row = %#v, want primary color %#v", got, solid(primaryColor))
	}
	if got := pixelAt(t, img, 4, titleBarHeight); got != solid(bodyColor) {
		t.Fatalf("first page row = %#v, want page background %#v", got, solid(bodyColor))
	}
	if got := pixelAt(t, img, 4, 599); got != solid(bodyColor) {
		t.Fatalf("last page row = %#v, want page background %#v", got, solid(bodyColor))
	}

	// The title and the caption glyphs are white ink on the primary color.
	whiteInk := 0
	for y := 0; y < titleBarHeight; y++ {
		for x := 0; x < defaultWindowWidth; x++ {
			c := pixelAt(t, img, x, y)
			if c.R > 230 && c.G > 230 && c.B > 230 {
				whiteInk++
			}
		}
	}
	if whiteInk < 30 {
		t.Fatalf("title bar has only %d near-white ink pixels; title and caption glyphs were not painted", whiteInk)
	}

	// Moving over the page raises its hover state. The caption bar is
	// chrome, not part of the page, so hovering it must clear that state.
	tt.MoveTo(ui.Point{X: 160, Y: 300})
	if !bodyHover {
		t.Fatal("hovering the page did not raise its hover state")
	}
	tt.MoveTo(ui.Point{X: 80, Y: 16})
	if bodyHover {
		t.Fatal("hovering the caption bar raised the page's hover state")
	}
	if !tt.DragRegionAt(ui.Point{X: 80, Y: 16}) {
		t.Fatal("empty title bar area is not a native drag region")
	}

	minimize, ok := tt.Find("最小化")
	if !ok {
		t.Fatal("minimize button was not exposed")
	}
	maximize, ok := tt.Find("最大化")
	if !ok {
		t.Fatal("maximize button was not exposed")
	}
	closeButton, ok := tt.Find("关闭")
	if !ok {
		t.Fatal("close button was not exposed")
	}
	for name, r := range map[string]ui.Rect{"minimize": minimize, "maximize": maximize, "close": closeButton} {
		if r.Y != 0 || r.H != titleBarHeight || r.W != titleBarButtonWidth {
			t.Fatalf("%s button rect = %+v, want y=0 height=%d width=%d", name, r, titleBarHeight, titleBarButtonWidth)
		}
	}
	if minimize.X != defaultWindowWidth-3*titleBarButtonWidth || maximize.X != minimize.X+titleBarButtonWidth || closeButton.X != maximize.X+titleBarButtonWidth {
		t.Fatalf("caption buttons are not packed at the trailing edge: %+v %+v %+v", minimize, maximize, closeButton)
	}
	if got := tt.MaximizeButton(); got != maximize {
		t.Fatalf("Win11 snap target = %+v, want maximize button rect %+v", got, maximize)
	}
	if tt.DragRegionAt(ui.Point{X: minimize.X + 2, Y: 16}) {
		t.Fatal("caption button was mistaken for a native drag region")
	}

	// Dragging blank title area moves the window, not a page or button.
	tt.ClickAt(ui.Point{X: 80, Y: 16})
	if got := tt.WindowDrags(); got != 1 {
		t.Fatalf("title bar drags = %d, want 1", got)
	}
	if win.minimized != 0 || win.toggles != 0 || win.closes != 0 {
		t.Fatalf("title bar drag invoked window controls: %+v", win)
	}

	if err := tt.Click("最小化"); err != nil {
		t.Fatal(err)
	}
	if win.minimized != 1 || win.toggles != 0 || win.closes != 0 {
		t.Fatalf("after minimize: %+v", win)
	}
	if err := tt.Click("最大化"); err != nil {
		t.Fatal(err)
	}
	if !win.maximized || win.toggles != 1 {
		t.Fatalf("maximize did not reach the window: %+v", win)
	}
	if !frame.maximized.Get() || !tt.HasText("还原") {
		t.Fatalf("maximized caption state was not refreshed: signal=%v texts=%q", frame.maximized.Get(), tt.Texts())
	}
	if _, old := tt.Find("最大化"); old {
		t.Fatal("maximize button still has its old label while window is maximized")
	}
	restore, ok := tt.Find("还原")
	if !ok || restore != maximize {
		t.Fatalf("restore button rect = %+v (found=%v), want %+v", restore, ok, maximize)
	}

	// Toggling the same button back restores the caption.
	if err := tt.Click("还原"); err != nil {
		t.Fatal(err)
	}
	if win.maximized || win.toggles != 2 || frame.maximized.Get() || !tt.HasText("最大化") {
		t.Fatalf("restore did not reach the window: %+v signal=%v texts=%q", win, frame.maximized.Get(), tt.Texts())
	}

	// Native maximize/unmaximize events (double-click, Win+Up, snapping)
	// drive the same glyph as the caption button.
	win.setMaximized(true)
	if !frame.maximized.Get() || !tt.HasText("还原") {
		t.Fatalf("native maximize was not reflected: signal=%v texts=%q", frame.maximized.Get(), tt.Texts())
	}
	win.setMaximized(false)
	if frame.maximized.Get() || !tt.HasText("最大化") {
		t.Fatalf("native unmaximize was not reflected: signal=%v texts=%q", frame.maximized.Get(), tt.Texts())
	}

	if err := tt.Hover("关闭"); err != nil {
		t.Fatal(err)
	}
	uiShot(t, tt, "titlebar-close-hover")
	if got := pixelAt(t, tt.Image(), int(closeButton.X)+2, int(closeButton.Y)+2); got != solid(titleBarCloseHover) {
		t.Fatalf("hovered close button = %#v, want %#v", got, solid(titleBarCloseHover))
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if win.closes != 1 {
		t.Fatalf("close calls = %d, want 1", win.closes)
	}
	if got := tt.WindowDrags(); got != 1 {
		t.Fatalf("caption button presses changed title drag count to %d", got)
	}
}

func TestFramelessCaptionBarStartsInMaximizedState(t *testing.T) {
	frame := newWindowFrame("已最大化")
	win := &fakeCaptionWindow{maximized: true}
	frame.attachController(win)
	tt := ui.NewTester(frame.wrap(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pageColor))
	}), defaultWindowWidth, defaultWindowHeight)
	if !frame.maximized.Get() {
		t.Fatal("frame did not read the window's initial maximized state")
	}
	if !tt.HasText("还原") {
		t.Fatalf("initially maximized window shows %q, want restore control", tt.Texts())
	}
}

func TestFramelessCaptionBarShowsAppIcon(t *testing.T) {
	frame := newWindowFrame("PushMe")
	tt := ui.NewTester(frame.wrap(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pageColor))
	}), defaultWindowWidth, defaultWindowHeight)
	uiShot(t, tt, "titlebar-icon")

	icon, ok := tt.Find("应用图标")
	if !ok {
		t.Fatal("caption bar does not expose the application icon")
	}
	want := ui.Rect{
		X: titleBarIconInset,
		Y: (titleBarHeight - titleBarIconSize) / 2,
		W: titleBarIconSize,
		H: titleBarIconSize,
	}
	if icon != want {
		t.Fatalf("caption bar icon rect = %+v, want %+v", icon, want)
	}
	title, ok := tt.Find("PushMe")
	if !ok || title.X < icon.X+icon.W+titleBarIconInset {
		t.Fatalf("caption title rect = %+v (found=%v), want it clear of icon %+v", title, ok, icon)
	}

	// The embedded mark is white panes over the same green as the caption.
	// Count the painted panes inside the icon's own rect so the title and
	// caption glyphs elsewhere on the bar cannot satisfy this check.
	img := tt.Image()
	whiteInk := 0
	for y := int(icon.Y); y < int(icon.Y+icon.H); y++ {
		for x := int(icon.X); x < int(icon.X+icon.W); x++ {
			c := pixelAt(t, img, x, y)
			if c.R > 230 && c.G > 230 && c.B > 230 {
				whiteInk++
			}
		}
	}
	if whiteInk < 30 {
		t.Fatalf("caption bar icon has only %d white panes; embedded logo was not painted", whiteInk)
	}
	// At this small size the gap between the panes is antialiased with the
	// caption green, but it must still be a gap rather than a solid mark.
	center := pixelAt(t, img, int(icon.X+icon.W/2), int(icon.Y+icon.H/2))
	if center.R > 230 && center.G > 230 && center.B > 230 {
		t.Fatalf("caption bar icon center = %#v, want the antialiased gap between white panes", center)
	}
	if !tt.DragRegionAt(ui.Point{X: icon.X + icon.W/2, Y: icon.Y + icon.H/2}) {
		t.Fatal("application icon was mistaken for an interactive control, not caption drag chrome")
	}
}
