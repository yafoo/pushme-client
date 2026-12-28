package ui

import (
	"io/fs"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	db "PushMe/internal/models"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestDetailBackgroundChoicesAndDefaultColors(t *testing.T) {
	if len(detailBackgroundOptions) != 8 {
		t.Fatalf("background choices = %d, want default, transparent and six note-paper presets", len(detailBackgroundOptions))
	}
	values := make(map[detailBackground]bool)
	keys := make(map[string]bool)
	for _, option := range detailBackgroundOptions {
		if values[option.Value] || option.Label == "" || option.Short == "" || option.Key == "" || keys[option.Key] {
			t.Fatalf("background option is duplicated or missing a label/key: %+v", option)
		}
		values[option.Value] = true
		keys[option.Key] = true
		if got := normalizeDetailBackground(option.Value); got != option.Value {
			t.Errorf("normalize(%q) = %q", option.Value, got)
		}
		switch option.Value {
		case detailBackgroundDefault:
			if option.LightHex != "" || option.DarkHex != "" {
				t.Errorf("default option should follow the message type, got fixed colors %+v", option)
			}
		case detailBackgroundTransparent:
			if option.LightHex != "" || option.DarkHex != "" {
				t.Errorf("transparent option should not have opaque preset colors: %+v", option)
			}
		default:
			if option.LightHex == "" || option.DarkHex == "" {
				t.Errorf("preset %q has no light/dark note-paper colors: %+v", option.Value, option)
			}
		}
	}
	for _, value := range []detailBackground{detailBackgroundDefault, detailBackgroundTransparent, detailBackgroundYellow, detailBackgroundPink, detailBackgroundGreen, detailBackgroundBlue, detailBackgroundPurple, detailBackgroundOrange} {
		if !values[value] {
			t.Errorf("background choices are missing %q", value)
		}
	}
	if got := normalizeDetailBackground("not-a-color"); got != detailBackgroundDefault {
		t.Fatalf("unknown background normalized to %q, want default", got)
	}
	if got := detailBackgroundColorFor(detailBackgroundTransparent, "data"); got != s.Transparent {
		t.Errorf("transparent choice = %v, want s.Transparent", got)
	}
	if got, want := detailBackgroundColorFor(detailBackgroundDefault, "data"), cardColor; got != want {
		t.Errorf("default data color = %v, want regular card color %v", got, want)
	}
	if got, want := detailBackgroundColorFor(detailBackgroundDefault, "note"), noteColor; got != want {
		t.Errorf("default note color = %v, want standard note paper %v", got, want)
	}
	if got, want := noteColor, s.LightDark(s.Hex(noteColorLight), s.Hex(noteColorDark)); got != want {
		t.Errorf("note paper = %v, want the standard light/dark yellow pair %v", got, want)
	}
	for _, option := range detailBackgroundOptions {
		if option.LightHex == "" {
			continue
		}
		want := s.LightDark(s.Hex(option.LightHex), s.Hex(option.DarkHex))
		for _, kind := range []string{"data", "note", "markdata", "chart", "echarts", "svg"} {
			if got := detailBackgroundColorFor(option.Value, kind); got != want {
				t.Errorf("%s on %s = %v, want preset %v", kind, option.Value, got, want)
			}
		}
	}
}

func TestTransparentDetailUsesTransparentRendererSurface(t *testing.T) {
	app := &App{}
	if got, want := app.rendererURL(42), "/index.html?id=42&theme=system"; got != want {
		t.Fatalf("ordinary renderer URL changed: got %q, want %q", got, want)
	}
	if got, want := app.detailRendererURL(42), "/index.html?id=42&theme=system&surface=transparent"; got != want {
		t.Fatalf("detail renderer URL = %q, want %q", got, want)
	}
	js, err := fs.ReadFile(rendererFS(), "renderer.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `params.get("surface") === "transparent"`) ||
		!strings.Contains(string(js), `rendered.backgroundColor = "transparent"`) {
		t.Fatal("renderer does not clear its chart surface for transparent detail windows")
	}
	css, err := fs.ReadFile(rendererFS(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), `html[data-surface="transparent"], html[data-surface="transparent"] body { background: transparent; }`) {
		t.Fatal("renderer page does not clear its own background for transparent detail windows")
	}
	if nativeIcon("more") == nil {
		t.Fatal("more icon is not embedded")
	}
}

func TestDataDetailMoreDialogDeleteAndBackgroundPersist(t *testing.T) {
	p, tt, _ := newCompactDetailTester(t, db.Msg{
		ID: 21, Type: "data", Title: "实时传感器", Date: "2026-12-25 13:40:00", Content: "23.5°C",
	})
	store := newDetailStateStore(filepath.Join(t.TempDir(), "detail-state.json"))
	p.app = &App{detailStates: store}

	tt.MoveTo(ui.Point{X: 150, Y: 150})
	tt.Advance(700 * time.Millisecond)
	pin, ok := tt.Find("置顶")
	if !ok {
		t.Fatalf("pin is missing: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: pin.X + pin.W/2, Y: pin.Y + pin.H/2})
	tt.Advance(350 * time.Millisecond)
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("more button is not clickable: %v", err)
	}
	tt.Advance(32 * time.Millisecond)
	if !p.moreOpen.Get() {
		t.Fatal("clicking more did not open the dialog")
	}
	dialog, ok := tt.Find("更多选项")
	if !ok {
		t.Fatalf("more dialog has no accessible title: %q", tt.Texts())
	}
	if dialog.X < 0 || dialog.Y < 0 || dialog.X+dialog.W > compactDetailContentSize || dialog.Y+dialog.H > compactDetailContentSize {
		t.Fatalf("more dialog does not fit the default detail: %+v", dialog)
	}
	deleteButton, ok := tt.Find("删除消息")
	if !ok {
		t.Fatalf("delete is not inside the more dialog: %q", tt.Texts())
	}
	if deleteButton.H < 30 || deleteButton.Y+deleteButton.H > dialog.Y+dialog.H {
		t.Fatalf("delete button is clipped in the default-size dialog: button=%+v dialog=%+v", deleteButton, dialog)
	}
	closeButton, ok := tt.Find("关闭弹窗")
	if !ok {
		t.Fatalf("close is not inside the more dialog: %q", tt.Texts())
	}
	if closeButton.X < deleteButton.X+deleteButton.W {
		t.Fatalf("close button = %+v, delete button = %+v; close should be to the right of delete", closeButton, deleteButton)
	}
	if math.Abs(float64(closeButton.Y-deleteButton.Y)) > 0.5 || math.Abs(float64(closeButton.H-deleteButton.H)) > 0.5 {
		t.Fatalf("close button = %+v, delete button = %+v; both buttons should share one row", closeButton, deleteButton)
	}
	if closeButton.H < 30 || closeButton.X+closeButton.W > dialog.X+dialog.W || closeButton.Y+closeButton.H > dialog.Y+dialog.H {
		t.Fatalf("close button is clipped in the default-size dialog: button=%+v dialog=%+v", closeButton, dialog)
	}
	for _, option := range detailBackgroundOptions {
		if _, ok := tt.Find(option.Label); !ok {
			t.Errorf("more dialog is missing background choice %q", option.Label)
		}
	}
	uiShot(t, tt, "data-detail-more-dialog")

	if err := tt.Click("关闭弹窗"); err != nil {
		t.Fatalf("close button in more dialog is not clickable: %v", err)
	}
	tt.Advance(32 * time.Millisecond)
	if p.moreOpen.Get() || p.confirm.Get() {
		t.Fatalf("after choosing close: more=%v confirm=%v, want both dialogs closed", p.moreOpen.Get(), p.confirm.Get())
	}
	p.moreOpen.Set(true)
	tt.Advance(32 * time.Millisecond)

	blue := detailBackgroundOptionByValue(t, detailBackgroundBlue)
	if err := tt.Click(blue.Label); err != nil {
		t.Fatalf("background swatch is not clickable: %v", err)
	}
	tt.Advance(32 * time.Millisecond)
	if got := p.background.Get(); got != detailBackgroundBlue {
		t.Fatalf("background signal = %q, want blue", got)
	}
	// Inspect the page itself rather than the dialog panel covering its center.
	p.moreOpen.Set(false)
	tt.Advance(32 * time.Millisecond)
	if got := pixelAt(t, tt.Image(), 20, 100); got != solid(s.Hex(blue.LightHex)) {
		t.Fatalf("page pixel after choosing blue = %v, want %v", got, solid(s.Hex(blue.LightHex)))
	}
	uiShot(t, tt, "data-detail-blue-background")
	if got, ok := store.get(21); !ok || got.Background != detailBackgroundBlue || !got.Open {
		t.Fatalf("saved state after choosing blue = %+v, ok=%v; want open with blue background", got, ok)
	}
	if got, ok := newDetailStateStore(store.path).get(21); !ok || got.Background != detailBackgroundBlue {
		t.Fatalf("reloaded state after choosing blue = %+v, ok=%v", got, ok)
	}

	p.moreOpen.Set(true)
	tt.Advance(32 * time.Millisecond)
	if err := tt.Click("删除消息"); err != nil {
		t.Fatalf("delete button in more dialog is not clickable: %v", err)
	}
	tt.Advance(32 * time.Millisecond)
	if p.moreOpen.Get() || !p.confirm.Get() {
		t.Fatalf("after choosing delete: more=%v confirm=%v, want the more dialog replaced by confirmation", p.moreOpen.Get(), p.confirm.Get())
	}
}

func TestTransparentDetailClearsRootBackground(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  db.Msg
	}{
		{name: "note", msg: db.Msg{ID: 23, Type: "note", Title: "便签", Date: "2026-12-28 13:00:00", Content: "透明测试"}},
		{name: "data", msg: db.Msg{ID: 24, Type: "data", Title: "数据", Date: "2026-12-28 13:00:00", Content: "23.5°C"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, tt, _ := newCompactDetailTester(t, tc.msg)
			p.background.Set(detailBackgroundTransparent)
			tt.Advance(32 * time.Millisecond)
			if got := tt.Image().RGBAAt(20, 100); got.A != 0 {
				t.Fatalf("transparent %s detail paints an opaque root pixel %v; the desktop cannot show through", tc.name, got)
			}

			p.background.Set(detailBackgroundBlue)
			tt.Advance(32 * time.Millisecond)
			if got, want := pixelAt(t, tt.Image(), 20, 100), solid(s.Hex("#BBDEFB")); got != want {
				t.Fatalf("blue %s detail pixel = %v, want opaque preset %v", tc.name, got, want)
			}
		})
	}
}

func TestNoteDefaultDetailBackgroundFollowsNotePaper(t *testing.T) {
	p, tt, _ := newCompactDetailTester(t, db.Msg{
		ID: 22, Type: "note", Title: "便签", Date: "2026-12-25 13:40:00", Content: "今天要买牛奶",
	})
	if got, want := p.detailBackgroundColor(), noteColor; got != want {
		t.Fatalf("default note detail background = %v, want %v", got, want)
	}
	tt.Advance(32 * time.Millisecond)
	if got := pixelAt(t, tt.Image(), 20, 100); got != solid(noteColor) {
		t.Fatalf("default note page pixel = %v, want note paper %v", got, solid(noteColor))
	}
	uiShot(t, tt, "note-detail-default-background")
	p.background.Set(detailBackgroundDefault)
	if got := p.detailBackgroundColor(); got != noteColor {
		t.Fatalf("default note choice did not keep note paper: %v", got)
	}
	p.background.Set(detailBackgroundBlue)
	if got := p.detailBackgroundColor(); got != detailBackgroundColorFor(detailBackgroundBlue, "note") {
		t.Fatalf("blue note background = %v, want the blue preset", got)
	}
}

func TestDetailStatePersistsAndNormalizesBackground(t *testing.T) {
	store := newDetailStateStore(filepath.Join(t.TempDir(), "detail-state.json"))
	state := dataDetailState{Open: true, Radius: 18, AlwaysOnTop: true, Background: detailBackgroundPurple}
	store.set(31, state, true)
	if got, ok := newDetailStateStore(store.path).get(31); !ok || got != state {
		t.Fatalf("reloaded state = %+v, ok=%v; want %+v", got, ok, state)
	}
	store.set(32, dataDetailState{Open: true, Background: "neon"}, true)
	if got, ok := store.get(32); !ok || got.Background != detailBackgroundDefault {
		t.Fatalf("unknown persisted background = %+v, ok=%v; want normalized to default", got, ok)
	}
}

func detailBackgroundOptionByValue(t *testing.T, value detailBackground) detailBackgroundOption {
	t.Helper()
	for _, option := range detailBackgroundOptions {
		if option.Value == value {
			return option
		}
	}
	t.Fatalf("no background option for %q", value)
	return detailBackgroundOption{}
}
