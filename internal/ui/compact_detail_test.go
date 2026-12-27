package ui

import (
	"bytes"
	"encoding/json"
	"image/color"
	"math"
	"path/filepath"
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
		pinned:     ui.NewSignal(false),
		corners:    newWindowCornerResize(),
	}
	// Compact details request a square outer size. The native frame hook makes
	// the page fill it, never leaving a short bottom strip that turns the page
	// into a rectangle.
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
	if compactDetailMinSize != 32 {
		t.Fatalf("compact detail minimum = %d, want 32", compactDetailMinSize)
	}
	for _, kind := range []string{"data", "markdata", "chart", "echarts", "svg", "note"} {
		opts := messageWindowOptions(db.Msg{Type: kind})
		if opts.UseContentSize || opts.Width != compactDetailContentSize || opts.Height != compactDetailContentSize {
			t.Errorf("%s detail = %v×%v content=%v, want %v×%v square outer and page size",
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
		if !opts.SkipTaskbar {
			t.Errorf("%s detail should stay out of the taskbar", kind)
		}
	}
	for _, kind := range []string{"text", "markdown", "url"} {
		opts := messageWindowOptions(db.Msg{Type: kind})
		if opts.Width != defaultWindowWidth || opts.Height != defaultWindowHeight {
			t.Errorf("%s detail window = %v×%v, want %v×%v",
				kind, opts.Width, opts.Height, defaultWindowWidth, defaultWindowHeight)
		}
		if !opts.Frameless || opts.UseContentSize || opts.CornerRadius != 0 || !opts.DisableShadow {
			t.Errorf("%s detail does not share the common window chrome: %+v", kind, opts)
		}
		if opts.SkipTaskbar {
			t.Errorf("%s detail should keep its taskbar button", kind)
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
		if opts.Width != tc.want || opts.Height != tc.want || opts.UseContentSize {
			t.Errorf("data detail with main width %d = %v×%v, want %d×%d",
				tc.homeWidth, opts.Width, opts.Height, tc.want, tc.want)
		}
	}
	if opts := messageWindowOptionsFor(db.Msg{Type: "markdown"}, 300); opts.Width != defaultWindowWidth {
		t.Errorf("ordinary detail followed the main width: got %d, want %d", opts.Width, defaultWindowWidth)
	}
}

// Charts have breathing room inside the rounded page. A compact chart is not
// an article: it has no header, footer, or ScrollView.
func TestCompactChartFitsContentWithoutScrolling(t *testing.T) {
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
				t.Fatalf("scrolling a chart that fits the page changed %d pixels in (%d,%d)–(%d,%d); the chart is overflowing", changed, minX, minY, maxX, maxY)
			}
		})
	}
}

// Free side-edge resizing can make the detail wide or tall. A bar or line
// chart must follow the padded page rectangle instead of staying square or
// being clipped by the rounded window region.
func TestCompactBarChartFollowsFreeResize(t *testing.T) {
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
		name          string
		width, height int
		layout        ui.Rect
	}{
		{"default-square", 300, 300, ui.Rect{X: 8, Y: 8, W: 284, H: 284}},
		{"wider-than-tall", 396, 300, ui.Rect{X: 8, Y: 8, W: 380, H: 284}},
		{"very-wide", 500, 300, ui.Rect{X: 8, Y: 8, W: 484, H: 284}},
		{"taller-than-wide", 300, 396, ui.Rect{X: 8, Y: 8, W: 284, H: 380}},
		{"large-square", 396, 500, ui.Rect{X: 8, Y: 8, W: 380, H: 484}},
		{"minimum", 32, 32, ui.Rect{X: 8, Y: 8, W: 16, H: 16}},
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

			// Check the painted series, not just the layout request. All of
			// the first series must be visible inside its canvas, with none
			// leaking past the canvas into the rounded margin. At the minimum
			// window size a bar is only a couple of pixels wide, so its edges
			// blend toward white; accept that antialiasing instead of requiring
			// the exact series color that larger, pixel-aligned bars contain.
			img := tt.Image()
			uiShot(t, tt, "chart-"+tc.name)
			minX, minY, maxX, maxY, painted := tc.width, tc.height, -1, -1, 0
			for y := 0; y < tc.height; y++ {
				for x := 0; x < tc.width; x++ {
					c := img.RGBAAt(x, y)
					// The first series is the legacy green #46bc99. A fully
					// painted pixel is exact; a bar edge blended at the minimum
					// size keeps the same green/blue channels but has a lighter
					// red channel. Do not use a broad "greenish" test here:
					// ClearType fringes on text are also greenish.
					sameSeries := c.R == palette[0].R && c.G == palette[0].G && c.B == palette[0].B
					blendedSeries := c.R > palette[0].R && c.R < palette[0].R+64 && c.G == palette[0].G && c.B == palette[0].B
					if sameSeries || blendedSeries {
						minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
						painted++
					}
				}
			}
			if painted == 0 {
				t.Fatal("no pixels from the first chart series were painted")
			}
			left, top := int(tc.layout.X), int(tc.layout.Y)
			right, bottom := int(tc.layout.X+tc.layout.W)-1, int(tc.layout.Y+tc.layout.H)-1
			if minX < left || minY < top || maxX > right || maxY > bottom {
				t.Fatalf("first series paints (%d,%d)–(%d,%d), outside its canvas (%d,%d)–(%d,%d)",
					minX, minY, maxX, maxY, left, top, right, bottom)
			}
		})
	}
}

// A pie chart keeps its circular proportions in a resized detail. Its drawing
// canvas is the largest centered square on the shorter side of the page; the
// extra space of a wide or tall window stays empty.
func TestCompactPieUsesCenteredSquareInResizedContent(t *testing.T) {
	data := nativeChartData{
		Type: "pie", List: []float64{94, 45, 19, 55, 67, 148, 31, 17},
		Label: []string{"产品", "研发", "市场", "销售", "客服", "渠道", "海外", "其他"},
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		width, height  int
		layout, canvas ui.Rect
	}{
		{"square", 300, 300, ui.Rect{X: 8, Y: 8, W: 284, H: 284}, ui.Rect{X: 8, Y: 8, W: 284, H: 284}},
		{"wide", 500, 300, ui.Rect{X: 8, Y: 8, W: 484, H: 284}, ui.Rect{X: 108, Y: 8, W: 284, H: 284}},
		{"tall", 300, 500, ui.Rect{X: 8, Y: 8, W: 284, H: 484}, ui.Rect{X: 8, Y: 108, W: 284, H: 284}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _, _ := newCompactDetailTester(t, db.Msg{
				ID: 11, Type: "chart", Title: "实时图表", Date: "2026-12-25 19:40:00", Content: string(raw),
			})
			tt := ui.NewTester(p.content(), float32(tc.width), float32(tc.height))
			tt.Frame()
			chart, ok := tt.Find("消息图表")
			if !ok {
				t.Fatalf("pie chart was not rendered: %q", tt.Texts())
			}
			assertChartRect(t, "layout", chart, tc.layout)
			assertChartRect(t, "pie canvas", fitChartCanvas(chart), tc.canvas)

			img := tt.Image()
			uiShot(t, tt, "pie-"+tc.name)
			palette := chartSeriesColors(data)
			painted := 0
			for y := 0; y < tc.height; y++ {
				for x := 0; x < tc.width; x++ {
					pixel := img.RGBAAt(x, y)
					for _, c := range palette {
						if pixel.R == c.R && pixel.G == c.G && pixel.B == c.B {
							painted++
							inside := float32(x) >= tc.canvas.X && float32(x) < tc.canvas.X+tc.canvas.W &&
								float32(y) >= tc.canvas.Y && float32(y) < tc.canvas.Y+tc.canvas.H
							if !inside {
								t.Fatalf("pie series color %v painted outside its square at (%d,%d), canvas %+v", c, x, y, tc.canvas)
							}
							break
						}
					}
				}
			}
			if painted == 0 {
				t.Fatal("no pie slice pixels were painted")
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
	if !tt.DragRegionAt(ui.Point{X: 112, Y: 16}) {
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
	tt.MoveTo(ui.Point{X: 112, Y: 16})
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
	if tt.DragRegionAt(ui.Point{X: 112, Y: 16}) {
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

func TestDataDetailPinTogglesTopmostAndShowsState(t *testing.T) {
	p, tt, _ := newCompactDetailTester(t, db.Msg{
		ID: 9, Type: "data", Title: "实时传感器", Date: "2026-12-25 13:40:00", Content: "23.5°C",
	})
	var calls []bool
	p.pinApplier = func(on bool) { calls = append(calls, on) }
	tt.MoveTo(ui.Point{X: 150, Y: 150})
	tt.Advance(700 * time.Millisecond)

	pin, ok := tt.Find("置顶")
	if !ok {
		t.Fatalf("bottom pin should stay visible while hovering the page: %q", tt.Texts())
	}
	if _, ok := tt.Find("删除消息"); ok {
		t.Fatal("delete should stay tucked behind the dock until the pointer reaches it")
	}
	// Hover the bottom pin; like the home dock, this reveals the upper
	// actions while the bottom button stays fixed.
	tt.MoveTo(ui.Point{X: 264, Y: 264})
	if !p.toolsHover.Get() {
		t.Fatal("hovering the data dock did not raise its tools state")
	}
	tt.Advance(350 * time.Millisecond)
	pin, ok = tt.Find("置顶")
	if !ok {
		t.Fatalf("floating dock has no pin button: %q", tt.Texts())
	}
	if got := accessLabelCount(tt, "置顶"); got != 1 {
		t.Fatalf("data detail exposes %d pin buttons, want 1", got)
	}
	deleteRect, ok := tt.Find("删除消息")
	if !ok || deleteRect.Y >= pin.Y {
		t.Fatalf("floating delete = %+v, pin = %+v; delete should be above pin", deleteRect, pin)
	}
	outlinePixels := brightPixelsIn(tt.Image(), pin)
	if outlinePixels == 0 {
		t.Fatal("unpinned pushpin outline was not painted")
	}

	if err := tt.Click("置顶"); err != nil {
		t.Fatalf("pin button is not clickable: %v", err)
	}
	tt.Advance(32 * time.Millisecond)
	if len(calls) != 1 || !calls[0] || !p.pinned.Get() {
		t.Fatalf("first pin click: native calls=%v signal=%v, want topmost", calls, p.pinned.Get())
	}
	if _, ok := tt.Find("取消置顶"); !ok {
		t.Fatalf("pinned caption has no unpin button: %q", tt.Texts())
	}
	if got := accessLabelCount(tt, "置顶"); got != 0 {
		t.Fatalf("pinned caption still exposes %d unpinned labels", got)
	}
	pinnedRect, _ := tt.Find("取消置顶")
	filledPixels := brightPixelsIn(tt.Image(), pinnedRect)
	if filledPixels == 0 || filledPixels == outlinePixels {
		t.Fatalf("pinned glyph has %d bright pixels, outline had %d; active state is not visually distinct", filledPixels, outlinePixels)
	}
	if got := accessLabelCount(tt, "取消置顶"); got != 1 {
		t.Fatalf("data detail exposes %d unpin buttons, want 1", got)
	}
	uiShot(t, tt, "data-detail-pinned-floating")

	if err := tt.Click("取消置顶"); err != nil {
		t.Fatalf("unpin button is not clickable: %v", err)
	}
	tt.Advance(32 * time.Millisecond)
	if len(calls) != 2 || calls[1] || p.pinned.Get() {
		t.Fatalf("second pin click: native calls=%v signal=%v, want normal window", calls, p.pinned.Get())
	}
	if _, ok := tt.Find("置顶"); !ok {
		t.Fatalf("caption did not return to the unpinned state: %q", tt.Texts())
	}
}

func TestDataDetailFloatingToolsFollowHomeAnimationAndOrder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   string
		labels []string // top to bottom
	}{
		{name: "data", kind: "data", labels: []string{"删除消息", "重置状态", "置顶"}},
		{name: "note", kind: "note", labels: []string{"删除消息", "编辑便签", "重置状态", "置顶"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, tt, _ := newCompactDetailTester(t, db.Msg{
				ID: 10, Type: tc.kind, Title: "实时传感器", Date: "2026-12-25 13:40:00", Content: "23.5°C",
			})
			tt.MoveTo(ui.Point{X: 150, Y: 150})
			tt.Advance(700 * time.Millisecond)
			if !p.pageHover.Get() || p.toolsHover.Get() {
				t.Fatalf("page hover=%v tools hover=%v, want the dock closed on the page only", p.pageHover.Get(), p.toolsHover.Get())
			}
			bottom := tc.labels[len(tc.labels)-1]
			if _, ok := tt.Find(bottom); !ok {
				t.Fatalf("bottom button %q is not visible while hovering the page: %q", bottom, tt.Texts())
			}
			for _, label := range tc.labels[:len(tc.labels)-1] {
				if _, ok := tt.Find(label); ok {
					t.Fatalf("upper button %q is visible before the dock is hovered", label)
				}
			}

			tt.MoveTo(ui.Point{X: 264, Y: 264})
			if !p.toolsHover.Get() {
				t.Fatal("hovering the bottom pin button did not open the dock")
			}
			tt.Advance(350 * time.Millisecond)
			previousBottom := float32(-1)
			for i, label := range tc.labels {
				rect, ok := tt.Find(label)
				if !ok {
					t.Fatalf("opened dock is missing %q: %q", label, tt.Texts())
				}
				if i > 0 && rect.Y <= previousBottom {
					t.Fatalf("%s dock order is wrong: %q at y=%v is not below previous button at y=%v", tc.kind, label, rect.Y, previousBottom)
				}
				previousBottom = rect.Y
			}
			uiShot(t, tt, "data-detail-"+tc.kind+"-dock")

			// Leaving the dock while staying on the page retracts the upper
			// buttons, exactly like the home dock, but keeps pin visible.
			tt.MoveTo(ui.Point{X: 150, Y: 150})
			if p.toolsHover.Get() || !p.pageHover.Get() {
				t.Fatalf("leaving dock: page hover=%v tools hover=%v", p.pageHover.Get(), p.toolsHover.Get())
			}
			tt.Advance(350 * time.Millisecond)
			if _, ok := tt.Find(bottom); !ok {
				t.Fatalf("bottom button %q disappeared with the upper dock: %q", bottom, tt.Texts())
			}
			for _, label := range tc.labels[:len(tc.labels)-1] {
				if _, ok := tt.Find(label); ok {
					t.Fatalf("upper button %q stayed visible after leaving the dock", label)
				}
			}
		})
	}
}

func TestDataDetailResetRestoresDefaultsAndPersists(t *testing.T) {
	p, _, _ := newCompactDetailTester(t, db.Msg{
		ID: 12, Type: "data", Title: "实时传感器", Date: "2026-12-25 13:40:00", Content: "23.5°C",
	})
	store := newDetailStateStore(filepath.Join(t.TempDir(), detailStateFileName))
	p.app = &App{detailStates: store}
	p.corners.radius = 50
	p.pinned.Set(true)
	var pinCalls []bool
	p.pinApplier = func(on bool) { pinCalls = append(pinCalls, on) }
	geometryResets := 0
	p.geometryReset = func() { geometryResets++ }

	p.resetDetailState()

	if geometryResets != 1 {
		t.Fatalf("geometry reset calls = %d, want 1", geometryResets)
	}
	if len(pinCalls) != 1 || pinCalls[0] || p.pinned.Get() {
		t.Fatalf("reset pin calls=%v signal=%v, want normal window", pinCalls, p.pinned.Get())
	}
	if p.corners.radius != defaultWindowCornerRadius || p.corners.effectiveRadius() != defaultWindowCornerRadius {
		t.Fatalf("reset radius = %d (effective %d), want default %d", p.corners.radius, p.corners.effectiveRadius(), defaultWindowCornerRadius)
	}
	want := dataDetailState{Open: true, Radius: defaultWindowCornerRadius, AlwaysOnTop: false}
	if got, ok := store.get(12); !ok || got != want {
		t.Fatalf("in-memory reset state = %+v ok=%v, want %+v", got, ok, want)
	}
	reloaded := newDetailStateStore(store.path)
	if got, ok := reloaded.get(12); !ok || got != want {
		t.Fatalf("persisted reset state = %+v ok=%v, want %+v", got, ok, want)
	}

	// Reset is a real reset even when already unpinned and at defaults.
	p.resetDetailState()
	if geometryResets != 2 {
		t.Fatalf("second geometry reset calls = %d, want 2", geometryResets)
	}
}

func brightPixelsIn(img interface{ RGBAAt(x, y int) color.RGBA }, rect ui.Rect) int {
	count := 0
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			c := img.RGBAAt(x, y)
			if c.R >= 220 && c.G >= 220 && c.B >= 220 {
				count++
			}
		}
	}
	return count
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
