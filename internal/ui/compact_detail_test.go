package ui

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
	"time"

	db "PushMe/internal/models"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func newCompactDetailTester(t *testing.T, m db.Msg) (*messagePage, *ui.Tester, *fakeCaptionWindow) {
	t.Helper()
	frame := newWindowFrame("消息内容")
	win := &fakeCaptionWindow{}
	frame.attachController(win)
	p := &messagePage{
		id:         m.ID,
		frame:      frame,
		msg:        ui.NewSignal(&m),
		rich:       ui.NewSignal[*mygo.WebView](nil),
		confirm:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
		corners:    newWindowCornerResize(),
	}
	// Compact details request a square content size. The native frame adds
	// transparent resize padding outside this page, never a short bottom strip
	// that turns the page into a rectangle.
	p.corners.fit(compactDetailContentSize, compactDetailContentSize)
	tt := ui.NewTester(p.content(), compactDetailContentSize, compactDetailContentSize)
	tt.Frame()
	return p, tt, win
}

// visibleTitleBarHeight counts the caption rows painted from the top edge at a
// point clear of the icon, title and window buttons.
func visibleTitleBarHeight(t *testing.T, tt *ui.Tester) int {
	t.Helper()
	img := tt.Image()
	bounds := img.Bounds()
	rows := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if pixelAt(t, img, 4, y) != solid(primaryColor) {
			break
		}
		rows++
	}
	return rows
}

func accessLabelCount(tt *ui.Tester, label string) int {
	count := 0
	for _, node := range tt.Access().Nodes {
		if node.Label == label {
			count++
		}
	}
	return count
}

func TestDataDetailWindowOptionsAndNonDataDefaults(t *testing.T) {
	for _, kind := range []string{"data", "markdata", "chart", "echarts", "svg", "note"} {
		opts := messageWindowOptions(db.Msg{Type: kind})
		if !opts.UseContentSize || opts.Width != compactDetailContentSize || opts.Height != compactDetailContentSize {
			t.Errorf("%s detail = %v×%v content=%v, want %v×%v square content",
				kind, opts.Width, opts.Height, opts.UseContentSize, compactDetailContentSize, compactDetailContentSize)
		}
		if !opts.Frameless {
			t.Errorf("%s detail should retain the frameless window", kind)
		}
		if opts.CornerRadius != 0 || !opts.DisableShadow {
			t.Errorf("%s detail asked DWM for corners/shadow: CornerRadius=%d DisableShadow=%v",
				kind, opts.CornerRadius, opts.DisableShadow)
		}
		if opts.MinWidth != compactDetailMinSize || opts.MinHeight != compactDetailMinSize {
			t.Errorf("%s detail minimum = %v×%v, want %v×%v",
				kind, opts.MinWidth, opts.MinHeight, compactDetailMinSize, compactDetailMinSize)
		}
	}
	for _, kind := range []string{"text", "markdown", "url"} {
		opts := messageWindowOptions(db.Msg{Type: kind})
		if opts.Width != defaultWindowWidth || opts.Height != defaultWindowHeight {
			t.Errorf("%s detail window = %v×%v, want %v×%v",
				kind, opts.Width, opts.Height, defaultWindowWidth, defaultWindowHeight)
		}
		if !opts.Frameless || !opts.UseContentSize || opts.CornerRadius != 0 || !opts.DisableShadow {
			t.Errorf("%s detail does not share the common window chrome: %+v", kind, opts)
		}
	}
	if got := messageWindowOptions(db.Msg{Type: "note"}).BackgroundColor; got != "#FFF8E1" {
		t.Errorf("note background = %q, want warm note color", got)
	}
	for _, tc := range []struct {
		homeWidth int
		want      int
	}{
		{homeWidth: 0, want: compactDetailContentSize},
		{homeWidth: 280, want: 280},
		{homeWidth: 300, want: 300},
		{homeWidth: 320, want: compactDetailContentSize},
		{homeWidth: 480, want: compactDetailContentSize},
	} {
		opts := messageWindowOptionsFor(db.Msg{Type: "data"}, tc.homeWidth)
		if opts.Width != tc.want || opts.Height != tc.want || !opts.UseContentSize {
			t.Errorf("data detail with main width %d = %v×%v, want %d×%d",
				tc.homeWidth, opts.Width, opts.Height, tc.want, tc.want)
		}
	}
	if opts := messageWindowOptionsFor(db.Msg{Type: "markdown"}, 300); opts.Width != defaultWindowWidth {
		t.Errorf("ordinary detail followed the main width: got %d, want %d", opts.Width, defaultWindowWidth)
	}
}

// Charts are square canvases with breathing room inside the rounded page. A
// compact chart is not an article: it has no header, footer, or ScrollView.
func TestCompactChartFitsSquareContentWithoutScrolling(t *testing.T) {
	cases := []nativeChartData{
		{Type: "bar", List: []float64{45, 94, 19, 45, 43}, Label: []string{"一月", "二月", "三月", "四月", "五月"}},
		{Type: "line", List: []float64{10, 45, 19, 94, 45, 43}, Label: []string{"一月", "二月", "三月", "四月", "五月", "六月"}},
		{Type: "pie", List: []float64{94, 45, 19, 55, 67, 148, 31, 17}, Label: []string{"产品", "研发", "市场", "销售", "客服", "渠道", "海外", "其他"}},
	}
	for _, data := range cases {
		t.Run(data.Type, func(t *testing.T) {
			raw, err := json.Marshal(data)
			if err != nil {
				t.Fatal(err)
			}
			_, tt, _ := newCompactDetailTester(t, db.Msg{
				ID: 11, Type: "chart", Title: "实时图表", Date: "2026-12-25 19:40:00", Content: string(raw),
			})
			chart, ok := tt.Find("消息图表")
			if !ok {
				t.Fatalf("chart was not rendered: %q", tt.Texts())
			}
			wantSide := float32(compactDetailContentSize - 2*compactDetailPadding)
			if chart.X != compactDetailPadding || chart.Y != compactDetailPadding || chart.W != wantSide || chart.H != wantSide {
				t.Fatalf("compact chart bounds = %+v, want a %v×%v square inset by %d DIPs", chart, wantSide, wantSide, compactDetailPadding)
			}

			tt.MoveTo(ui.Point{X: 150, Y: 150})
			// Let both the caption (180ms) and the floating delete button
			// (500ms) finish their hover animations before taking a baseline.
			tt.Advance(700 * time.Millisecond)
			beforeImage := tt.Image()
			before := append([]byte(nil), beforeImage.Pix...)
			tt.Scroll(ui.Point{X: 150, Y: 150}, 0, 300)
			tt.Advance(220 * time.Millisecond)
			afterImage := tt.Image()
			if !bytes.Equal(before, afterImage.Pix) {
				minX, minY, maxX, maxY, changed := compactDetailContentSize, compactDetailContentSize, -1, -1, 0
				for y := 0; y < compactDetailContentSize; y++ {
					for x := 0; x < compactDetailContentSize; x++ {
						if beforeImage.RGBAAt(x, y) != afterImage.RGBAAt(x, y) {
							changed++
							minX, maxX = min(minX, x), max(maxX, x)
							minY, maxY = min(minY, y), max(maxY, y)
						}
					}
				}
				t.Fatalf("scrolling a chart that fits the page changed %d pixels in (%d,%d)–(%d,%d); the square is overflowing", changed, minX, minY, maxX, maxY)
			}
		})
	}
}

// Free side-edge resizing can make the detail wide or tall. The chart must
// stay a centered square inside the new page instead of following its width,
// growing past the short side, or being clipped by the rounded window region.
func TestCompactChartFitsAndCentersAfterFreeResize(t *testing.T) {
	data := nativeChartData{
		Type: "bar", List: []float64{45, 94, 19, 45, 43},
		Label: []string{"一月", "二月", "三月", "四月", "五月"},
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	palette := chartSeriesColors(data)
	for _, tc := range []struct {
		name           string
		width, height  int
		layout, canvas ui.Rect
	}{
		{"default-square", 300, 300, ui.Rect{X: 8, Y: 8, W: 284, H: 284}, ui.Rect{X: 8, Y: 8, W: 284, H: 284}},
		{"wider-than-tall", 396, 300, ui.Rect{X: 8, Y: 8, W: 380, H: 284}, ui.Rect{X: 56, Y: 8, W: 284, H: 284}},
		{"very-wide", 500, 300, ui.Rect{X: 8, Y: 8, W: 484, H: 284}, ui.Rect{X: 108, Y: 8, W: 284, H: 284}},
		{"taller-than-wide", 300, 396, ui.Rect{X: 8, Y: 56, W: 284, H: 284}, ui.Rect{X: 8, Y: 56, W: 284, H: 284}},
		{"large-square", 396, 500, ui.Rect{X: 8, Y: 60, W: 380, H: 380}, ui.Rect{X: 8, Y: 60, W: 380, H: 380}},
		{"minimum", 160, 160, ui.Rect{X: 8, Y: 8, W: 144, H: 144}, ui.Rect{X: 8, Y: 8, W: 144, H: 144}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _, _ := newCompactDetailTester(t, db.Msg{
				ID: 11, Type: "chart", Title: "实时图表", Date: "2026-12-25 19:40:00", Content: string(raw),
			})
			tt := ui.NewTester(p.content(), float32(tc.width), float32(tc.height))
			tt.Frame()
			chart, ok := tt.Find("消息图表")
			if !ok {
				t.Fatalf("chart was not rendered: %q", tt.Texts())
			}
			assertChartRect(t, "layout", chart, tc.layout)
			assertChartRect(t, "drawing canvas", fitChartCanvas(chart), tc.canvas)
			if tc.canvas.W != tc.canvas.H {
				t.Fatalf("drawing canvas is not square: %+v", tc.canvas)
			}

			// Check the painted series, not just the layout request. All of
			// the first series must be visible inside its square, with none
			// leaking past the canvas into the rounded margin.
			img := tt.Image()
			minX, minY, maxX, maxY, painted := tc.width, tc.height, -1, -1, 0
			for y := 0; y < tc.height; y++ {
				for x := 0; x < tc.width; x++ {
					c := img.RGBAAt(x, y)
					if c.R == palette[0].R && c.G == palette[0].G && c.B == palette[0].B {
						minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
						painted++
					}
				}
			}
			if painted == 0 {
				t.Fatal("no pixels from the first chart series were painted")
			}
			left, top := int(tc.canvas.X), int(tc.canvas.Y)
			right, bottom := int(tc.canvas.X+tc.canvas.W)-1, int(tc.canvas.Y+tc.canvas.H)-1
			if minX < left || minY < top || maxX > right || maxY > bottom {
				t.Fatalf("first series paints (%d,%d)–(%d,%d), outside its canvas (%d,%d)–(%d,%d)",
					minX, minY, maxX, maxY, left, top, right, bottom)
			}
		})
	}
}

func assertChartRect(t *testing.T, name string, got, want ui.Rect) {
	t.Helper()
	if math.Abs(float64(got.X-want.X)) > 0.01 || math.Abs(float64(got.Y-want.Y)) > 0.01 ||
		math.Abs(float64(got.W-want.W)) > 0.01 || math.Abs(float64(got.H-want.H)) > 0.01 {
		t.Fatalf("%s = %+v, want %+v", name, got, want)
	}
}

func TestDataDetailFloatingCaptionSlidesOverContentAndFollowsLiveUpdates(t *testing.T) {
	const (
		title   = "实时传感器"
		date    = "2026-12-25 13:40:00"
		content = "23.5°C"
	)
	p, tt, win := newCompactDetailTester(t, db.Msg{
		ID: 7, Type: "data", Title: title, Date: date, Content: content,
	})
	uiShot(t, tt, "data-detail-compact")

	// Data details no longer repeat their title and timestamp in the page.
	if tt.HasText(title) || tt.HasText(date) {
		t.Fatalf("unhovered data detail still shows its header: %q", tt.Texts())
	}
	if tt.HasText("消息内容") {
		t.Fatalf("data detail still has a static caption above its floating one: %q", tt.Texts())
	}
	if !tt.HasText(content) {
		t.Fatalf("data detail body was not rendered: %q", tt.Texts())
	}
	if got := visibleTitleBarHeight(t, tt); got != 0 {
		t.Fatalf("title bar is visible before the pointer enters the page: %d rows", got)
	}
	bodyBefore, ok := tt.Find(content)
	if !ok {
		t.Fatal("data detail body has no bounds")
	}
	if bodyBefore.X != compactDetailPadding || bodyBefore.Y != compactDetailPadding {
		t.Fatalf("data body starts at (%v,%v), want %d DIPs from both page edges", bodyBefore.X, bodyBefore.Y, compactDetailPadding)
	}
	if bodyBefore.Y >= titleBarHeight {
		t.Fatalf("test body starts at y=%v, expected it beneath the floating caption", bodyBefore.Y)
	}

	tt.MoveTo(ui.Point{X: 150, Y: 150})
	if !p.pageHover.Get() {
		t.Fatal("entering the data page did not raise its hover state")
	}
	if got := visibleTitleBarHeight(t, tt); got <= 0 || got >= titleBarHeight {
		t.Fatalf("caption at entrance = %d visible rows, want it partway down from above", got)
	}
	tt.Advance(220 * time.Millisecond)
	if got := visibleTitleBarHeight(t, tt); got != titleBarHeight {
		t.Fatalf("resting caption = %d rows, want %d", got, titleBarHeight)
	}
	uiShot(t, tt, "data-detail-compact-titlebar")

	bodyAfter, ok := tt.Find(content)
	if !ok || bodyAfter != bodyBefore {
		t.Fatalf("floating caption moved page content: before=%+v after=%+v ok=%v", bodyBefore, bodyAfter, ok)
	}
	titleRect, ok := tt.Find(title)
	if !ok {
		t.Fatalf("caption title %q not found: %q", title, tt.Texts())
	}
	dateRect, ok := tt.Find(date)
	if !ok {
		t.Fatalf("caption timestamp %q not found: %q", date, tt.Texts())
	}
	if titleRect.Y < 0 || dateRect.Y < 0 {
		t.Fatalf("resting caption text is clipped: title=%+v date=%+v", titleRect, dateRect)
	}
	if dateRect.Y < titleRect.Y+titleRect.H-0.01 {
		t.Fatalf("timestamp is not beneath the title: title=%+v date=%+v", titleRect, dateRect)
	}
	if dateRect.H >= titleRect.H {
		t.Fatalf("timestamp is not smaller than the title: title=%+v date=%+v", titleRect, dateRect)
	}
	if dateRect.X != titleRect.X {
		t.Fatalf("timestamp is not aligned with the title: title=%+v date=%+v", titleRect, dateRect)
	}
	if !tt.DragRegionAt(ui.Point{X: 120, Y: 16}) {
		t.Fatal("floating caption does not act as a native drag region")
	}
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("floating caption is missing %q: %q", label, tt.Texts())
		}
		if got := accessLabelCount(tt, label); got != 1 {
			t.Fatalf("data detail exposes %d %q buttons, want one floating caption", got, label)
		}
	}
	if got := accessLabelCount(tt, title); got != 1 {
		t.Fatalf("data detail exposes %d copies of title %q, want one", got, title)
	}
	if tt.HasText("消息内容") {
		t.Fatalf("static caption is still present behind the floating caption: %q", tt.Texts())
	}

	// Moving from the page onto the overlay must not make it retract.
	tt.MoveTo(ui.Point{X: 120, Y: 16})
	tt.Advance(100 * time.Millisecond)
	if !p.pageHover.Get() || visibleTitleBarHeight(t, tt) != titleBarHeight {
		t.Fatal("moving onto the floating caption closed it")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("floating close button is not clickable: %v", err)
	}
	if win.closes != 1 {
		t.Fatalf("floating close button calls = %d, want 1", win.closes)
	}

	// Live snapshots update both caption lines and the page body in place.
	updated := db.Msg{
		ID: 7, Type: "data", Title: "更新后的传感器", Date: "2026-12-25 14:10:00", Content: "36.8°C",
	}
	p.msg.Set(&updated)
	tt.Advance(32 * time.Millisecond)
	for _, want := range []string{"更新后的传感器", "2026-12-25 14:10:00", "36.8°C"} {
		if !tt.HasText(want) {
			t.Fatalf("live data detail is missing updated text %q: %q", want, tt.Texts())
		}
	}
	for _, old := range []string{title, date, content} {
		if tt.HasText(old) {
			t.Fatalf("live data detail still shows old text %q: %q", old, tt.Texts())
		}
	}

	// Leaving the page makes the caption take no input while it slides back up.
	tt.MoveTo(ui.Point{X: 330, Y: 160})
	if p.pageHover.Get() {
		t.Fatal("leaving the data page did not clear its hover state")
	}
	tt.Advance(45 * time.Millisecond)
	if got := visibleTitleBarHeight(t, tt); got <= 0 || got >= titleBarHeight {
		t.Fatalf("caption while leaving = %d visible rows, want it partway up", got)
	}
	if tt.DragRegionAt(ui.Point{X: 120, Y: 16}) {
		t.Fatal("leaving caption still accepts drags")
	}
	if err := tt.Click("关闭"); err == nil {
		t.Fatal("leaving caption still accepts button clicks")
	}
	if win.closes != 1 {
		t.Fatalf("leaving caption handled a click: closes=%d", win.closes)
	}
	tt.Advance(220 * time.Millisecond)
	if got := visibleTitleBarHeight(t, tt); got != 0 {
		t.Fatalf("caption did not finish sliding away: %d rows remain", got)
	}
	if tt.HasText("更新后的传感器") || tt.HasText("2026-12-25 14:10:00") {
		t.Fatalf("hidden caption still exposes its text: %q", tt.Texts())
	}

	// Re-entering brings the same caption back from above.
	tt.MoveTo(ui.Point{X: 150, Y: 150})
	tt.Advance(220 * time.Millisecond)
	if visibleTitleBarHeight(t, tt) != titleBarHeight || !tt.HasText("更新后的传感器") {
		t.Fatal("caption did not reopen on re-entry")
	}
}

func TestDataDetailUsesTheDashboardValueStyle(t *testing.T) {
	const content = "23.5°C"
	_, tt, _ := newCompactDetailTester(t, db.Msg{ID: 8, Type: "data", Content: content})
	rect, ok := tt.Find(content)
	if !ok {
		t.Fatalf("data detail value was not rendered: %q", tt.Texts())
	}

	// Plain message bodies use small gray text. A data reading keeps the
	// dashboard's prominent primary-color treatment in its compact detail.
	img := tt.Image()
	primaryPixels := 0
	minX, maxX := img.Bounds().Max.X, -1
	minY := img.Bounds().Max.Y
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			pixel := pixelAt(t, img, x, y)
			if pixel.R == 255 && pixel.G == 255 && pixel.B == 255 {
				continue
			}
			minX, maxX = min(minX, x), max(maxX, x)
			minY = min(minY, y)
			if pixel == solid(primaryColor) {
				primaryPixels++
			}
		}
	}
	if primaryPixels == 0 {
		t.Fatalf("data detail value has no %v pixels; it is still using the plain body style", solid(primaryColor))
	}
	if maxX < 0 {
		t.Fatal("data detail value painted no pixels")
	}
	if center := (float64(minX) + float64(maxX) + 1) / 2; math.Abs(center-compactDetailContentSize/2) > 1 {
		t.Fatalf("data detail value is centered at x=%v, want the page center", center)
	}
	if minY < int(rect.Y)+25 {
		t.Fatalf("data detail value starts at y=%d, want the dashboard's 25-DIP top padding inside its body", minY)
	}
}

func TestNoteEditorKeepsWhiteCardsOnTheRegularWindowBackground(t *testing.T) {
	p := &noteEditorPage{
		title: ui.NewSignal(""), content: ui.NewSignal(""), notice: ui.NewSignal(""), confirm: ui.NewSignal(false),
	}
	tt := ui.NewTester(p.view, defaultWindowWidth, defaultWindowHeight)
	tt.Frame()
	img := tt.Image()
	if got := pixelAt(t, img, 4, 4); got != solid(pageColor) {
		t.Fatalf("note editor page background = %v, want the regular window background %v", got, solid(pageColor))
	}
	if got := windowDefaults("新建便签").BackgroundColor; got != "#f5f5f5" {
		t.Fatalf("note editor window background = %q, want regular window background", got)
	}
	title, ok := tt.Find("标题")
	if !ok {
		t.Fatalf("note editor title field was not rendered: %q", tt.Texts())
	}
	if title.X != 8 || title.Y != 8 {
		t.Fatalf("note editor title field = %+v, want the 8-DIP content inset", title)
	}
}
