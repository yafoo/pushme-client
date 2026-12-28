package ui

import (
	"log"
	"strconv"

	"PushMe/internal/setting"

	"github.com/egoist/mygo"
)

// The outer WebView follows the window appearance; SVG/HTML documents inside
// their sandboxed frame keep their authored white canvas so dark app chrome
// does not erase dark ink in user content.
const richViewBackground = "light-dark(#ffffff, #24272d)"

func (a *App) rendererURL(id uint) string {
	return "/index.html?id=" + idString(id) + "&theme=" + setting.NormalizeTheme(a.themePreference())
}

// detailRendererURL is used only by compact details. Their native page paints
// the chosen background (including transparency), so the rich renderer must
// not cover it with an opaque canvas of its own.
func (a *App) detailRendererURL(id uint) string {
	return a.rendererURL(id) + "&surface=transparent"
}

// updateRendererTheme asks an already loaded rich document to switch its
// ECharts palette. The page also reads the query parameter at startup, so a
// newly opened chart is correct before this call arrives.
func updateRendererTheme(v *mygo.WebView, mode string) {
	if v == nil || v.IsDestroyed() {
		return
	}
	script := "window.setPushMeTheme && window.setPushMeTheme(" + strconv.Quote(setting.NormalizeTheme(mode)) + ");"
	if _, err := v.Page().Eval(script); err != nil {
		log.Printf("更新图表主题失败: %v", err)
	}
}

type rendererThemePage interface {
	updateRendererTheme(string)
}

func (a *App) updateOpenRendererThemes(mode string) {
	if a == nil {
		return
	}
	for _, page := range a.windows {
		if p, ok := page.(rendererThemePage); ok {
			p.updateRendererTheme(mode)
		}
	}
}
