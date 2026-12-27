package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"PushMe/internal/core"
	db "PushMe/internal/models"
	"PushMe/internal/setting"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func uiShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("PUSHME_UI_SHOT_DIR"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOldStyleHomeRendersCardsAndFloatingControls(t *testing.T) {
	a := &App{status: ui.NewSignal(core.Status{API: true, HostEnabled: true, HostConnected: true})}
	now := time.Now()
	date := now.Format("2006-01-02 15:04:05")
	messages := []db.Msg{
		{ID: 1, Title: "hello markdown", Content: "PushMe 一个简单轻量的Android消息通知客户端！\n官网：https://push.i-i.me/", Date: date, Type: "markdown"},
		{ID: 2, Title: "hello text", Content: "PushMe，一个简单轻量的Android消息通知客户端！", Date: date, Type: "text"},
		{ID: 3, Title: "hello emoji", Content: "PushMe，一个简单轻量的Android消息通知客户端！", Date: date, Type: "text", User: "我的分组", Face: "🤩"},
		{ID: 4, Title: "hello all", Content: "PushMe，一个简单轻量的Android消息通知客户端！", Date: date, Type: "markdown", User: "风景", Face: "✨", Theme: "s"},
	}
	h := &homeWindow{
		app:        a,
		messages:   ui.NewSignalFunc(messages, slices.Equal),
		hasMore:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	tt := ui.NewTester(h.view, 316, 539)
	if !tt.HasText("hello markdown") || !tt.HasText("hello all") || !tt.HasText("我的分组") {
		t.Fatalf("home texts = %q", tt.Texts())
	}
	if got := shortDate(date); got != now.Format("15:04") {
		t.Fatalf("short date = %q", got)
	}
	uiShot(t, tt, "home")
	h.pageHover.Set(true)
	tt.Advance(600 * time.Millisecond)
	uiShot(t, tt, "home-dock")
	h.toolsHover.Set(true)
	tt.Advance(400 * time.Millisecond)
	uiShot(t, tt, "home-tools")
	h.pageHover.Set(false)
	tt.Frame()
	h.toolsHover.Set(false)
}

func TestFramedHomeUsesContentAreaBelowCaption(t *testing.T) {
	now := time.Now().Format("2006-01-02 15:04:05")
	h := &homeWindow{
		app: &App{status: ui.NewSignal(core.Status{API: true})},
		messages: ui.NewSignalFunc([]db.Msg{
			{ID: 1, Title: "framed message", Content: "preview", Date: now, Type: "text"},
		}, slices.Equal),
		hasMore:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	h.frame = newWindowFrame("PushMe")
	h.frame.attachController(&fakeCaptionWindow{})
	tt := ui.NewTester(h.frame.wrap(h.view), defaultWindowWidth, defaultWindowHeight)
	if !tt.HasText("PushMe") || !tt.HasText("framed message") {
		t.Fatalf("framed home texts = %q", tt.Texts())
	}
	img := tt.Image()
	if got := pixelAt(t, img, 4, 4); got != solid(primaryColor) {
		t.Fatalf("home caption = %#v, want primary color %#v", got, solid(primaryColor))
	}
	if got := pixelAt(t, img, 4, titleBarHeight); got != solid(pageColor) {
		t.Fatalf("home content starts with %#v, want page color %#v", got, solid(pageColor))
	}

	// The floating dock is anchored to the page below the caption, not to
	// the native window's top edge. It keeps its bottom inset and full
	// circle at the requested window size.
	h.pageHover.Set(true)
	tt.Advance(600 * time.Millisecond)
	uiShot(t, tt, "home-framed-dock")
	anchorY := defaultWindowHeight - titleBarHeight - 46
	if got := pixelAt(t, tt.Image(), 270, anchorY); got.G < 150 || got.G <= got.R+40 {
		t.Fatalf("bottom dock button not found below caption at (270,%d): %#v", anchorY, got)
	}
}

func TestPluginsPageUsesOriginalCardLayout(t *testing.T) {
	p := &pluginsPage{
		plugins: ui.NewSignalFunc([]db.Plugin{
			{ID: 1, Title: "自动转发", State: 1},
			{ID: 2, Title: "关键词过滤", State: 0},
		}, slices.Equal),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	tt := ui.NewTester(p.view, 316, 539)
	if !tt.HasText("自动转发") || !tt.HasText("关键词过滤") {
		t.Fatalf("plugin texts = %q", tt.Texts())
	}
	p.pageHover.Set(true)
	tt.Advance(600 * time.Millisecond)
	uiShot(t, tt, "plugins")
}

func TestMessageDetailRendersNativeContent(t *testing.T) {
	m := db.Msg{ID: 7, Title: "hello markdown", Content: "# PushMe\n\n一个简单轻量的消息通知客户端！", Date: "2026-05-27 15:46:37", Type: "markdown"}
	a := &App{}
	p := &messagePage{
		app:        a,
		id:         m.ID,
		msg:        ui.NewSignal(&m),
		rich:       ui.NewSignal[*mygo.WebView](nil),
		confirm:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	// The message page shows an empty placeholder when no WebView exists;
	// native Markdown is rendered without a window and needs no page APIs.
	tt := ui.NewTester(p.view, 316, 539)
	if !tt.HasText("hello markdown") || !tt.HasText("PushMe") {
		t.Fatalf("detail texts = %q", tt.Texts())
	}
	uiShot(t, tt, "message")
}

func TestDashboardRendersNativeDataAndNoteCards(t *testing.T) {
	a := &App{}
	list := []db.Msg{
		{ID: 1, Title: "hello data", Content: "20", Date: "2025-11-19 09:27:14", Type: "data"},
		{ID: 2, Title: "hello markdata", Content: "| IP | UV | PV |\n|---|---|---|\n| 今日 | 36 | 72 |", Date: "2025-11-04 10:58:20", Type: "markdata"},
		{ID: 3, Title: "便签", Content: "**提醒**：周五发版", Date: "2025-11-04 10:58:20", Type: "note"},
		{ID: 4, Title: "hello chart", Content: `{"type":"bar","list":[45,94,19],"label":["一月","二月","三月"]}`, Date: "2025-11-04 10:59:31", Type: "chart"},
	}
	p := &dashboardPage{app: a, messages: ui.NewSignalFunc(list, slices.Equal), web: map[uint]*mygo.WebView{}, pageHover: ui.NewSignal(false)}
	tt := ui.NewTester(p.view, 316, 539)
	if !tt.HasText("hello data") || !tt.HasText("hello markdata") || !tt.HasText("便签") {
		t.Fatalf("dashboard texts = %q", tt.Texts())
	}
	uiShot(t, tt, "dashboard")
}

// The dashboard's narrow cards keep chart canvases square. A bar chart that
// fills its parent in a message detail must not grow taller than the card here.
func TestDashboardChartCardsStaySquare(t *testing.T) {
	for _, width := range []float32{141.5, 316} {
		page := &dashboardPage{app: &App{}}
		message := db.Msg{
			ID: 4, Title: "hello chart", Type: "chart", Date: "2026-12-26 12:00:00",
			Content: `{"type":"bar","list":[45,94,19],"label":["一月","二月","三月"]}`,
		}
		tt := ui.NewTester(func() { page.card(message) }, width, 400)
		tt.Frame()
		chart, ok := tt.Find("消息图表")
		if !ok {
			t.Fatalf("width %.1f: dashboard chart was not rendered: %q", width, tt.Texts())
		}
		if chart.W <= 0 || chart.W != chart.H {
			t.Fatalf("width %.1f: dashboard chart bounds = %+v, want a square canvas", width, chart)
		}
	}
}

func TestDashboardUsesMoreColumnsWhenWider(t *testing.T) {
	for width, want := range map[int]int{100: 1, 225: 2, 316: 2, 450: 3, 620: 4} {
		if got := dashboardColumnCount(width); got != want {
			t.Fatalf("column count at %dpx = %d, want %d", width, got, want)
		}
	}
	list := make([]db.Msg, 8)
	for i := range list {
		list[i] = db.Msg{ID: uint(i + 1), Title: "card", Content: "ok", Type: "text"}
	}
	cols := splitDashboardColumns(list, 4)
	if len(cols) != 4 {
		t.Fatalf("column count = %d, want 4", len(cols))
	}
	for i, col := range cols {
		if len(col) != 2 {
			t.Fatalf("column %d has %d cards, want 2", i, len(col))
		}
	}
	p := &dashboardPage{messages: ui.NewSignalFunc(list, slices.Equal), pageHover: ui.NewSignal(false), width: ui.NewSignal(620)}
	tt := ui.NewTester(p.view, 620, 539)
	if !tt.HasText("card") {
		t.Fatal("wide dashboard did not render its cards")
	}
}

func TestAvatarColorStable(t *testing.T) {
	if avatarColor("风景") != avatarColor("风景") {
		t.Fatal("avatar color is not stable")
	}
	if avatarColor("风景") == avatarColor("我的分组") && len(avatarPalette) > 1 {
		// Not guaranteed in theory, but these two sample names are distinct.
		t.Fatal("sample avatar colors unexpectedly equal")
	}
}

func floatingGreenRuns(tt *ui.Tester) [][2]int {
	var runs [][2]int
	for y := 350; y < 525; y++ {
		c := color.NRGBAModel.Convert(tt.Image().At(270, y)).(color.NRGBA)
		if c.G > 150 && int(c.G) > int(c.R)+40 {
			if len(runs) == 0 || y > runs[len(runs)-1][1]+1 {
				runs = append(runs, [2]int{y, y})
			} else {
				runs[len(runs)-1][1] = y
			}
		}
	}
	return runs
}

// The old CSS stacked the upper buttons in the last button's slot, behind
// it, and opened them by turning their -42px margins positive. The native
// dock keeps that picture: the bottom button stays fixed and on top, the
// upper buttons slide out from underneath it, and on leave they sink back
// underneath it instead of fading away at their own slots.
func TestFloatingToolsRiseFromBelowWithoutMovingBottomButton(t *testing.T) {
	now := time.Now().Format("2006-01-02 15:04:05")
	messages := []db.Msg{
		{ID: 1, Title: "message", Content: "preview", Date: now, Type: "text"},
	}
	h := &homeWindow{
		app:        &App{status: ui.NewSignal(core.Status{})},
		messages:   ui.NewSignalFunc(messages, slices.Equal),
		hasMore:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	tt := ui.NewTester(h.view, 316, 539)
	tt.Frame()
	h.pageHover.Set(true)
	tt.Advance(600 * time.Millisecond)
	base := color.NRGBAModel.Convert(tt.Image().At(270, 493)).(color.NRGBA)
	if base.G < 150 || base.G <= base.R+40 {
		t.Fatalf("bottom floating button not found at anchor: %#v", base)
	}
	// The opaque interior includes the dashboard glyph. It must stay
	// pixel-for-pixel unchanged while either upper button passes behind it.
	type corePixel struct {
		x, y int
		c    color.NRGBA
	}
	var core []corePixel
	for y := 472; y <= 514; y++ {
		for x := 264; x <= 306; x++ {
			if (x-285)*(x-285)+(y-493)*(y-493) <= 15*15 {
				core = append(core, corePixel{x, y, color.NRGBAModel.Convert(tt.Image().At(x, y)).(color.NRGBA)})
			}
		}
	}
	anchorIntact := func() bool {
		for _, p := range core {
			if c := color.NRGBAModel.Convert(tt.Image().At(p.x, p.y)).(color.NRGBA); c != p.c {
				return false
			}
		}
		return true
	}
	greenRuns := func() [][2]int { return floatingGreenRuns(tt) }
	anchor := greenRuns()
	if len(anchor) != 1 {
		t.Fatalf("collapsed dock runs = %v, want the one bottom button", anchor)
	}

	h.toolsHover.Set(true)
	tt.Advance(time.Millisecond)
	start := greenRuns()
	if len(start) != 1 || start[0][0] < anchor[0][0]-1 {
		t.Fatalf("upper buttons visible away from the bottom slot at entrance start: %v, anchor=%v", start, anchor)
	}
	if !anchorIntact() {
		t.Fatal("bottom button changed when the upper buttons started underneath it")
	}

	tt.Advance(30 * time.Millisecond)
	early := greenRuns()
	if len(early) == 0 || early[0][0] >= anchor[0][0] {
		t.Fatalf("upper buttons did not emerge above the bottom slot: early=%v anchor=%v", early, anchor)
	}
	if !anchorIntact() {
		t.Fatal("bottom button changed while the upper buttons emerged from behind it")
	}

	tt.Advance(270 * time.Millisecond)
	final := greenRuns()
	if len(final) != 3 {
		t.Fatalf("open dock runs = %v, want refresh, settings and the fixed dashboard", final)
	}
	if early[0][0] <= final[0][0] {
		t.Fatalf("entrance did not rise all the way from the bottom slot to the resting slots: early=%v final=%v", early, final)
	}
	if final[2] != anchor[0] || !anchorIntact() {
		t.Fatalf("bottom button anchor moved: closed=%v open=%v", anchor[0], final[2])
	}

	h.toolsHover.Set(false)
	tt.Advance(30 * time.Millisecond)
	leaving := greenRuns()
	if len(leaving) == 0 || leaving[0][0] <= final[0][0] {
		t.Fatalf("exit did not move the upper buttons downward from their resting slots: open=%v leaving=%v", final, leaving)
	}
	if leaving[len(leaving)-1][1] > final[2][1] {
		t.Fatalf("exit drew a button below the fixed anchor: open=%v leaving=%v", final, leaving)
	}
	if !anchorIntact() {
		t.Fatal("bottom button changed while the upper buttons slid behind it")
	}

	tt.Advance(30 * time.Millisecond)
	passing := greenRuns()
	if len(passing) == 0 || passing[0][0] <= final[0][0] {
		t.Fatalf("upper buttons stopped descending too early: open=%v passing=%v", final, passing)
	}
	// Their lower portion is already behind the fixed button; only the
	// part still above its top edge is visible. They never paint over it.
	if len(passing) < 2 || passing[0][1] >= final[2][0] {
		t.Fatalf("passing buttons were not tucked behind the fixed anchor: open=%v passing=%v", final, passing)
	}
	if passing[len(passing)-1][1] > final[2][1] || !anchorIntact() {
		t.Fatalf("fixed anchor did not cover the passing buttons: open=%v passing=%v", final, passing)
	}

	tt.Advance(40 * time.Millisecond)
	tucked := greenRuns()
	if len(tucked) != 1 || tucked[0][0] < final[2][0]-1 {
		t.Fatalf("upper buttons still protruded after reaching the fixed button: open=%v tucked=%v", final, tucked)
	}
	if !anchorIntact() {
		t.Fatal("bottom button changed as the upper buttons disappeared underneath it")
	}

	tt.Advance(250 * time.Millisecond)
	if got := greenRuns(); len(got) != 1 || got[0] != final[2] {
		t.Fatalf("exit left wrong dock state: got %v, want bottom run %v", got, final[2])
	}
}

// Real pointer movement, rather than setting toolsHover directly: leaving
// the bottom button for either upper button crosses the transparent gap in
// the dock. That gap must keep the dock open, and leaving the whole dock
// must close it without moving the anchor.
func TestFloatingToolsHoverCrossesGapsAndClosesOnLeave(t *testing.T) {
	h := &homeWindow{
		app:        &App{status: ui.NewSignal(core.Status{})},
		messages:   ui.NewSignalFunc([]db.Msg(nil), slices.Equal),
		hasMore:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	tt := ui.NewTester(h.view, 316, 539)
	tt.Frame()
	tt.MoveTo(ui.Point{X: 270, Y: 493})
	tt.Advance(600 * time.Millisecond)
	if !h.pageHover.Get() || !h.toolsHover.Get() {
		t.Fatalf("hovering the bottom button: page=%v dock=%v", h.pageHover.Get(), h.toolsHover.Get())
	}
	open := floatingGreenRuns(tt)
	if len(open) != 3 {
		t.Fatalf("hovering the bottom button shows runs %v, want three buttons", open)
	}

	// The gap between the dashboard and the middle button.
	tt.MoveTo(ui.Point{X: 270, Y: 469})
	tt.Advance(16 * time.Millisecond)
	if !h.toolsHover.Get() {
		t.Fatal("crossing the first gap closed the dock")
	}
	// The middle and top button slots, then the gap above the top button.
	// A hovered button may show its tooltip over another button, so check
	// the dock's state here rather than counting uninterrupted green pixels.
	for _, y := range []float32{444, 394, 375} {
		tt.MoveTo(ui.Point{X: 270, Y: y})
		tt.Advance(16 * time.Millisecond)
		if !h.toolsHover.Get() {
			t.Fatalf("pointer at y=%v closed the dock", y)
		}
	}

	// Moving away over the page (not out of the window) closes the dock.
	tt.MoveTo(ui.Point{X: 150, Y: 469})
	tt.Advance(400 * time.Millisecond)
	if h.toolsHover.Get() {
		t.Fatal("dock stayed open after the pointer left it")
	}
	if got := floatingGreenRuns(tt); len(got) != 1 || got[0] != open[2] {
		t.Fatalf("closed dock runs = %v, want anchored bottom run %v", got, open[2])
	}
	// It opens again on re-entry and can be closed by leaving the page.
	tt.MoveTo(ui.Point{X: 270, Y: 493})
	tt.Advance(350 * time.Millisecond)
	if !h.toolsHover.Get() {
		t.Fatal("dock did not reopen on re-entry")
	}
	tt.MoveTo(ui.Point{X: 270, Y: 375})
	tt.Advance(350 * time.Millisecond)
	if !h.toolsHover.Get() {
		t.Fatal("moving from the bottom button into the top gap closed the dock")
	}
	if got := floatingGreenRuns(tt); len(got) != 3 {
		t.Fatalf("reopened dock runs = %v, want three buttons", got)
	}
	tt.MoveTo(ui.Point{X: 5, Y: 469})
	tt.Advance(16 * time.Millisecond)
	if !h.pageHover.Get() || h.toolsHover.Get() {
		t.Fatalf("leaving the page: page=%v dock=%v", h.pageHover.Get(), h.toolsHover.Get())
	}
}

func TestAppWiresCoreMessageNotifications(t *testing.T) {
	if err := db.InitDb(filepath.Join(t.TempDir(), "data.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.Db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store, err := setting.NewStore(filepath.Join(t.TempDir(), "setting.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Api.Enable = false
	cfg.Host.Enable = false
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	a := New(c, store)
	msg, err := c.Process(context.Background(), db.Msg{Title: "native alert", Content: "body", Type: "text"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-a.notifications:
		if got.ID != msg.ID {
			t.Fatalf("queued notification id = %d, want %d", got.ID, msg.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("core did not pass the text message to the UI notification queue")
	}
}

func TestSpeechTextModes(t *testing.T) {
	msg := db.Msg{Title: "警报", Content: "<b>磁盘</b> 已满", User: "alice", Type: "html"}
	if got := speechText(msg, "title"); got != "[alice] 警报" {
		t.Fatalf("title speech = %q", got)
	}
	if got := speechText(msg, "content"); got != "磁盘 已满" {
		t.Fatalf("content speech = %q", got)
	}
	if got := speechText(msg, "title+content"); got != "[alice] 警报，磁盘 已满" {
		t.Fatalf("combined speech = %q", got)
	}
}

func TestNotificationBodyKeepsLongContentAndRemovesMarkup(t *testing.T) {
	long := strings.Repeat("磁盘空间不足，请及时处理。", 120)
	if got := notificationBody(long, "text"); got != long {
		t.Fatalf("plain notification body was changed or truncated: %d runes, want %d", len([]rune(got)), len([]rune(long)))
	}
	if got := notificationBody("## **警告**&nbsp; <b>磁盘</b> &amp; 内存\n<script>alert(1)</script>", "html"); got != "警告 磁盘 内存" {
		t.Fatalf("cleaned notification body = %q", got)
	}
}

func TestSettingsShowsProtocolAndCertificateControls(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	cert := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	store, err := setting.NewStore(filepath.Join(t.TempDir(), "setting.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Host = setting.HostType{Enable: true, Protocol: "TCP", Tls: "自签名证书", Ip: "127.0.0.1", Port: "8883", PushKey: "test", Cert: cert}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	p := newSettingsState(&App{store: store})
	p.load()
	p.current.Set("host")
	tt := ui.NewTester(p.view, 316, 900)
	if !tt.HasText("TCP") || !tt.HasText("自签名证书") || !tt.HasText("获取证书") {
		t.Fatalf("settings texts do not include MQTT certificate controls: %q", tt.Texts())
	}
	if p.certInfo.Peek() == "" {
		t.Fatal("certificate details were not populated")
	}
	uiShot(t, tt, "settings")
}

func TestAllWindowDefaultsUseRequestedVisibleFramelessSize(t *testing.T) {
	if got := windowDefaults("任意窗口"); got.Width != defaultWindowWidth || got.Height != defaultWindowHeight ||
		got.UseContentSize || !got.Frameless || got.CornerRadius != 0 || !got.DisableShadow {
		t.Fatalf("window defaults = %dx%d content=%v frameless=%v DWM radius=%d disableShadow=%v, want %dx%d visible outer bounds, frameless with our own rounded region and no DWM shadow",
			got.Width, got.Height, got.UseContentSize, got.Frameless, got.CornerRadius, got.DisableShadow,
			defaultWindowWidth, defaultWindowHeight)
	}
	if defaultWindowWidth != 300 || defaultWindowHeight != 600 || defaultWindowCornerRadius != 8 {
		t.Fatalf("common window defaults = %dx%d radius %d, want 300x600 radius 8",
			defaultWindowWidth, defaultWindowHeight, defaultWindowCornerRadius)
	}
}

func TestNativeChartPortRendersAllLegacyKinds(t *testing.T) {
	cases := []nativeChartData{
		{Type: "bar", List: []float64{45, 94, 19, 45, 43}, Label: []string{"一月", "二月", "三月", "四月", "五月"}},
		{Type: "line", List: []float64{10, 45, 19, 94, 45, 43}, Label: []string{"一月", "二月", "三月", "四月", "五月", "六月"}},
		{Type: "pie", List: []float64{94, 45, 19, 55, 67, 148, 31, 17}, Label: []string{"产品", "研发", "市场", "销售", "客服", "渠道", "海外", "其他"}},
	}
	for _, c := range cases {
		data := c
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		view := func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Background(s.Hex("#ffffff"))).Children(func() {
				nativeChartBlock(string(raw), false)
			})
		}
		tt := ui.NewTester(view, 316, 320)
		uiShot(t, tt, "chart-"+data.Type)
		if data.Type == "pie" {
			// Every label must stay inside the chart. Rotating the label
			// around the canvas origin instead of its own anchor threw
			// labels off the top and bottom edges.
			img := tt.Image()
			b := img.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					if x >= b.Min.X+2 && x < b.Max.X-2 && y >= b.Min.Y+2 && y < b.Max.Y-2 {
						continue
					}
					c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
					if c.R < 250 || c.G < 250 || c.B < 250 {
						t.Fatalf("pie content touches the canvas edge at (%d,%d): %#v", x, y, c)
					}
				}
			}
		}
	}
}

// Draw callbacks run on every paint, including paints caused by scrolling a
// page. A chart's series colors are data, not something to randomize on each
// paint: the legacy canvas kept its bitmap between scrolls. Repaint the same
// chart several times and require its pixels to stay identical.
func TestNativeChartColorsStayStableAcrossRepaints(t *testing.T) {
	cases := []nativeChartData{
		{Type: "bar", List: []float64{45, 94, 19, 45, 43}, Label: []string{"一月", "二月", "三月", "四月", "五月"}},
		{Type: "pie", List: []float64{94, 45, 19, 55, 67, 148, 31, 17}, Label: []string{"产品", "研发", "市场", "销售", "客服", "渠道", "海外", "其他"}},
	}
	for _, c := range cases {
		data := c
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		view := func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Background(s.Hex("#ffffff"))).Children(func() {
				nativeChartBlock(string(raw), false)
			})
		}
		tt := ui.NewTester(view, 316, 320)
		first := append([]byte(nil), tt.Image().Pix...)
		for i := 0; i < 3; i++ {
			tt.Frame()
			next := tt.Image().Pix
			if !bytes.Equal(first, next) {
				t.Fatalf("%s chart colors changed on repaint %d", data.Type, i+1)
			}
		}

		colors := chartSeriesColors(data)
		if len(colors) != len(data.List) {
			t.Fatalf("%s palette has %d colors for %d series", data.Type, len(colors), len(data.List))
		}
		seen := make(map[s.Color]bool, len(colors))
		for i, color := range colors {
			if seen[color] {
				t.Fatalf("%s palette repeats color %v at series %d", data.Type, color, i)
			}
			seen[color] = true
			if i == 0 && color != s.Hex("#46bc99") {
				t.Fatalf("%s first series = %v, want legacy brand green", data.Type, color)
			}
		}
	}
}

// The zero grid line is inset by half a device pixel. At fractional display
// scales a native fill that ends at the unsnapped chart bottom can round one
// physical pixel lower than that line. Keep the bars flush with the line in
// the narrow dashboard card as well as in the wider detail view.
func TestNativeBarChartEndsAtZeroGridLine(t *testing.T) {
	data := nativeChartData{Type: "bar", List: []float64{102, 45, 35, 290, 176, 95}}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	palette := chartSeriesColors(data)
	cases := []struct {
		name  string
		width float32
		scale float32
	}{
		{"card-150-percent", 145, 1.5},
		{"card-175-percent", 145, 1.75},
		{"card-125-percent", 150, 1.25},
		{"wide-card-175-percent", 147, 1.75},
		{"detail-150-percent", 316, 1.5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view := func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff"))).Children(func() {
					nativeChartBlock(string(raw), false)
				})
			}
			tt := ui.NewTester(view, tc.width, tc.width)
			tt.SetScale(tc.scale)
			img := tt.Image()

			barBottom := -1
			for y := 0; y < img.Rect.Dy(); y++ {
				for x := 0; x < img.Rect.Dx(); x++ {
					c := img.RGBAAt(x, y)
					if c.R == palette[0].R && c.G == palette[0].G && c.B == palette[0].B {
						barBottom = y
						break
					}
				}
			}
			// The last grid line is the zero baseline. Its right end is clear
			// of both bars and labels, so the line's actual snapped row can
			// be compared directly with the bar's last painted row.
			gridBottom := -1
			for y := 0; y < img.Rect.Dy(); y++ {
				c := img.RGBAAt(img.Rect.Dx()-2, y)
				if c.R == 238 && c.G == 238 && c.B == 238 {
					gridBottom = y
				}
			}
			if barBottom < 0 || gridBottom < 0 {
				t.Fatalf("could not find chart pixels: bar bottom=%d, zero line=%d", barBottom, gridBottom)
			}
			if barBottom > gridBottom {
				t.Fatalf("bar bottom row %d extends below zero line row %d", barBottom, gridBottom)
			}
		})
	}
}

const supportedTestSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="60" viewBox="0 0 120 60">
<defs><linearGradient id="g" x1="0" x2="1"><stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#ff0000"/></linearGradient></defs>
<rect x="0" y="0" width="120" height="60" fill="url(#g)"/>
<circle cx="90" cy="30" r="20" fill="#00ff00"/>
<text x="8" y="38" font-size="16" fill="#0000ff">SVG</text>
</svg>`

func TestNativeSVGSupportsShapesGradientAndTextWithoutWebView(t *testing.T) {
	doc, ok := nativeSVG(supportedTestSVG)
	if !ok {
		t.Fatalf("supported SVG declined: %q", doc.Unsupported())
	}
	if w, h := doc.Size(); w != 120 || h != 60 {
		t.Fatalf("SVG size = %v x %v, want 120 x 60", w, h)
	}
	if again, _ := nativeSVG(supportedTestSVG); again != doc {
		t.Fatal("repeated view rebuilds parsed the same SVG again instead of using the cache")
	}
	if needsWebView(&db.Msg{Type: "svg", Content: supportedTestSVG}) {
		t.Fatal("supported SVG should be rendered by MyGo, not a WebView")
	}
	if !needsWebView(&db.Msg{Type: "echarts", Content: "{}"}) || !needsWebView(&db.Msg{Type: "html", Content: "<p>hi</p>"}) {
		t.Fatal("ECharts and HTML must keep using the WebView renderer")
	}

	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Background(s.Hex("#ffffff"))).Children(func() {
			nativeSVGBlock(doc)
		})
	}, 120, 100)
	img := tt.Image()
	red := color.NRGBAModel.Convert(img.At(8, 8)).(color.NRGBA)
	green := color.NRGBAModel.Convert(img.At(90, 30)).(color.NRGBA)
	if red.R < 240 || red.G > 15 || red.B > 15 {
		t.Fatalf("SVG gradient/shape pixel = %#v, want red", red)
	}
	if green.G < 240 || green.R > 15 || green.B > 15 {
		t.Fatalf("SVG circle pixel = %#v, want green", green)
	}
	foundBlue := false
	for y := 20; y < 45 && !foundBlue; y++ {
		for x := 8; x < 50; x++ {
			blue := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if blue.B > 180 && blue.R < 60 && blue.G < 60 {
				foundBlue = true
				break
			}
		}
	}
	if !foundBlue {
		t.Fatal("SVG text was not rasterized in its blue fill")
	}
}

func TestUnsupportedSVGKeepsSandboxedWebViewFallback(t *testing.T) {
	cases := map[string]string{
		"embedded image": `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><image href="data:image/png;base64,AA==" width="40" height="40"/></svg>`,
		"SMIL animation": `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><rect width="40" height="40" fill="red"><animate attributeName="width" to="0" dur="1s"/></rect></svg>`,
		"filter":         `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><defs><filter id="f"><feGaussianBlur stdDeviation="2"/></filter></defs><rect width="40" height="40" filter="url(#f)"/></svg>`,
		"broken XML":     `<svg><rect`,
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			if _, ok := nativeSVG(source); ok {
				t.Fatal("native SVG renderer accepted a document it cannot faithfully draw")
			}
			if !needsWebView(&db.Msg{Type: "svg", Content: source}) {
				t.Fatal("unsupported SVG did not fall back to the WebView renderer")
			}
		})
	}
}
