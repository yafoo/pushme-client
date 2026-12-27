package ui

import (
	"encoding/json"
	"image/color"
	"path/filepath"
	"testing"

	"PushMe/internal/core"
	"PushMe/internal/setting"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type themeRecorderPage struct {
	mode string
}

func (p *themeRecorderPage) pageKey() string          { return "theme-recorder" }
func (p *themeRecorderPage) pageWindow() *mygo.Window { return nil }
func (p *themeRecorderPage) onEvent(core.Event)       {}
func (p *themeRecorderPage) cleanup()                 {}
func (p *themeRecorderPage) updateRendererTheme(mode string) {
	p.mode = mode
}

func solidForTheme(theme *ui.Theme, c s.Color) color.NRGBA {
	resolved := theme.Resolve(c)
	return color.NRGBA{R: resolved.R, G: resolved.G, B: resolved.B, A: resolved.A}
}

func TestWindowFollowsThemePreferenceAndSystemAppearance(t *testing.T) {
	app := &App{themeMode: ui.NewSignal(setting.ThemeSystem)}
	frame := newWindowFrame("主题测试", app)
	tt := ui.NewTester(frame.wrap(func() {
		ui.Text("主题内容").Style(s.TextColor(titleInk))
	}), defaultWindowWidth, defaultWindowHeight)
	tt.Frame()

	light := solidForTheme(appLightTheme(), pageColor)
	dark := solidForTheme(appDarkTheme(), pageColor)
	if light == dark {
		t.Fatal("light and dark page colors must differ")
	}
	checkBackground := func(name string, want color.NRGBA) {
		t.Helper()
		if got := pixelAt(t, tt.Image(), 4, titleBarHeight+4); got != want {
			t.Fatalf("%s: page background = %v, want %v", name, got, want)
		}
	}

	checkBackground("system light", light)
	tt.SetDark(true)
	checkBackground("system dark", dark)
	tt.SetDark(false)
	checkBackground("system back to light", light)

	app.themeMode.Set(setting.ThemeDark)
	tt.Frame()
	checkBackground("forced dark on light desktop", dark)
	app.themeMode.Set(setting.ThemeLight)
	tt.Frame()
	checkBackground("forced light", light)

	tt.SetDark(true)
	checkBackground("forced light on dark desktop", light)
	app.themeMode.Set(setting.ThemeSystem)
	tt.Frame()
	checkBackground("system follows dark desktop", dark)
}

func TestThemeModeNotifiesOpenRenderersAndSyncsSavedPreference(t *testing.T) {
	recorder := &themeRecorderPage{}
	app := &App{
		themeMode: ui.NewSignal(setting.ThemeSystem),
		windows:   map[string]childPage{"chart": recorder},
	}
	app.setThemeMode(" DARK ")
	if got := app.themePreference(); got != setting.ThemeDark {
		t.Fatalf("theme preference = %q, want dark", got)
	}
	if recorder.mode != setting.ThemeDark {
		t.Fatalf("open renderer got theme %q, want dark", recorder.mode)
	}
	if got := app.rendererURL(42); got != "/index.html?id=42&theme=dark" {
		t.Fatalf("new renderer URL = %q", got)
	}

	store, err := setting.NewStore(filepath.Join(t.TempDir(), "setting.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.System.Theme = setting.ThemeLight
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	app.store = store
	app.syncThemeFromStore()
	if got := app.themePreference(); got != setting.ThemeLight {
		t.Fatalf("synced theme preference = %q, want light", got)
	}
	if recorder.mode != setting.ThemeLight {
		t.Fatalf("open renderer after sync got theme %q, want light", recorder.mode)
	}
	if got := app.rendererURL(42); got != "/index.html?id=42&theme=light" {
		t.Fatalf("renderer URL after sync = %q", got)
	}
}

func TestSettingsSavePersistsAndAppliesTheme(t *testing.T) {
	store, err := setting.NewStore(filepath.Join(t.TempDir(), "setting.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Api.Enable, cfg.Host.Enable = false, false
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	app := &App{core: c, store: store, themeMode: ui.NewSignal(setting.ThemeSystem)}
	p := newSettingsState(app)
	p.fillForm(store.Get())
	p.current.Set("system")
	tt := ui.NewTester(p.view, defaultWindowWidth, defaultWindowHeight)
	if !tt.HasText("外观主题") || !tt.HasText("跟随系统") {
		t.Fatalf("system settings do not show the appearance theme control: %q", tt.Texts())
	}

	p.sTheme.Set(setting.ThemeDark)
	p.save()
	if got := p.notice.Peek(); got != "设置已保存" {
		t.Fatalf("save notice = %q", got)
	}
	if got := store.Get().System.Theme; got != setting.ThemeDark {
		t.Fatalf("saved theme = %q, want dark", got)
	}
	if got := app.themePreference(); got != setting.ThemeDark {
		t.Fatalf("applied theme = %q, want dark", got)
	}
}

func TestNativeChartRepaintsWithDarkPalette(t *testing.T) {
	raw, err := json.Marshal(nativeChartData{
		Type:  "bar",
		List:  []float64{45, 94, 19, 45, 43},
		Label: []string{"一月", "二月", "三月", "四月", "五月"},
	})
	if err != nil {
		t.Fatal(err)
	}
	view := func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(cardColor)).Children(func() {
			nativeChartBlock(string(raw), false)
		})
	}
	tt := ui.NewTester(view, 316, 320)
	tt.SetDark(true)
	img := tt.Image()
	if got, want := pixelAt(t, img, 4, 4), solidForTheme(appDarkTheme(), cardColor); got != want {
		t.Fatalf("dark chart canvas = %v, want %v", got, want)
	}
	wantGrid := solidForTheme(appDarkTheme(), chartGridInk)
	lightGrid := solid(chartGridInk)
	gridFound, lightGridFound := false, false
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		c := pixelAt(t, img, img.Bounds().Dx()-2, y)
		if c == wantGrid {
			gridFound = true
		}
		if c == lightGrid {
			lightGridFound = true
		}
	}
	if !gridFound {
		t.Fatalf("dark chart has no %v grid line pixels", wantGrid)
	}
	if lightGridFound {
		t.Fatalf("dark chart still paints the light %v grid line", lightGrid)
	}
}
