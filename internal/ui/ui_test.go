package ui

import (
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

// The bottom button is the stable anchor while the two buttons above it
// rise into their slots. Earlier all three also animated Position, which
// made the bottom button jump toward the middle, overlap, and then slide
// back down as it faded in.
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
	greenRuns := func() [][2]int {
		var runs [][2]int
		for y := 350; y < 525; y++ {
			c := color.NRGBAModel.Convert(tt.Image().At(270, y)).(color.NRGBA)
			green := c.G > 150 && int(c.G) > int(c.R)+40
			if green {
				if len(runs) == 0 || y > runs[len(runs)-1][1]+1 {
					runs = append(runs, [2]int{y, y})
				} else {
					runs[len(runs)-1][1] = y
				}
			}
		}
		return runs
	}
	if got := greenRuns(); len(got) != 1 {
		t.Fatalf("collapsed dock runs = %v, want the one bottom button", got)
	}

	h.toolsHover.Set(true)
	tt.Advance(50 * time.Millisecond)
	early := greenRuns()
	if len(early) != 3 {
		t.Fatalf("entering dock runs = %v, want three separate buttons", early)
	}
	if c := color.NRGBAModel.Convert(tt.Image().At(270, 493)).(color.NRGBA); c != base {
		t.Fatalf("bottom button moved or changed during entrance: got %#v, want %#v", c, base)
	}
	// All buttons start their entrance below their final slots. The upper
	// two must travel upward while the anchored bottom button stays put.
	tt.Advance(300 * time.Millisecond)
	final := greenRuns()
	if len(final) != 3 || early[0][0] <= final[0][0] || early[1][0] <= final[1][0] {
		t.Fatalf("entrance did not rise upward: early=%v final=%v", early, final)
	}
	if early[2][0] != final[2][0] || early[2][1] != final[2][1] {
		t.Fatalf("bottom button anchor moved: early=%v final=%v", early[2], final[2])
	}

	h.toolsHover.Set(false)
	tt.Advance(50 * time.Millisecond)
	if c := color.NRGBAModel.Convert(tt.Image().At(270, 493)).(color.NRGBA); c != base {
		t.Fatalf("bottom button moved or changed during exit: got %#v, want %#v", c, base)
	}
	tt.Advance(300 * time.Millisecond)
	if got := greenRuns(); len(got) != 1 || got[0] != final[2] {
		t.Fatalf("exit left wrong dock state: got %v, want bottom run %v", got, final[2])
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

func TestAllWindowDefaultsMatchOriginalSize(t *testing.T) {
	if got := windowDefaults("任意窗口"); got.Width != 316 || got.Height != 539 {
		t.Fatalf("window defaults = %dx%d, want 316x539", got.Width, got.Height)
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
			ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Background(s.Hex("#ffffff"))).Children(func() {
				nativeChartBlock(string(raw))
			})
		}
		tt := ui.NewTester(view, 316, 320)
		uiShot(t, tt, "chart-"+data.Type)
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
