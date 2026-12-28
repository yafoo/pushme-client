package ui

import (
	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"PushMe/internal/setting"
)

const (
	// Keep the default note and the yellow preset in sync. This soft
	// butter-yellow leans slightly cooler than the old warm amber note paper.
	noteColorLight = "#FFF2A6"
	noteColorDark  = "#4A3F24"
)

var (
	primaryColor = s.Hex("#46bc99")
	secondary    = s.LightDark(s.Hex("#FF6633"), s.Hex("#FF8A65"))
	pageColor    = s.LightDark(s.Hex("#f5f5f5"), s.Hex("#17191d"))
	cardColor    = s.LightDark(s.Hex("#ffffff"), s.Hex("#24272d"))
	cardHover    = s.LightDark(s.Hex("#f5f5f5"), s.Hex("#2e323a"))
	borderColor  = s.LightDark(s.Hex("#dddddd"), s.Hex("#383d47"))
	noteColor    = s.LightDark(s.Hex(noteColorLight), s.Hex(noteColorDark))
	noteInk      = s.LightDark(s.Hex("#4E342E"), s.Hex("#F2D8C9"))
	titleInk     = s.LightDark(s.Hex("#000000"), s.Hex("#F0F2F4"))
	bodyInk      = s.LightDark(s.Hex("#666666"), s.Hex("#C4C8CE"))
	dateInk      = s.LightDark(s.Hex("#555555"), s.Hex("#A8AEB8"))
	mutedInk     = s.LightDark(s.Hex("#888888"), s.Hex("#9BA1AA"))
	subtleInk    = s.LightDark(s.Hex("#999999"), s.Hex("#9097A3"))
	noteMutedInk = s.LightDark(s.Hex("#8D6E63"), s.Hex("#C4A79A"))
	noteLinkInk  = s.LightDark(s.Hex("#6D4C41"), s.Hex("#E2B9A8"))
	dangerColor  = s.LightDark(s.Hex("#D9534F"), s.Hex("#F16B6B"))
	dangerText   = s.Hex("#ffffff")
	linkInk      = s.LightDark(s.Hex("#1677b8"), s.Hex("#70c4f2"))
	onlineColor  = s.LightDark(s.Hex("#1890ff"), s.Hex("#59a7ff"))
	statusBarBG  = s.LightDark(s.RGBA(255, 255, 255, 0.72), s.RGBA(23, 25, 29, 0.82))
	offlineColor = s.LightDark(s.Hex("#CCCCCC"), s.Hex("#5b626e"))

	chartAxisInk  = s.LightDark(s.RGBA(51, 51, 51, 0.8), s.RGBA(220, 225, 232, 0.82))
	chartMutedInk = s.LightDark(s.RGBA(102, 102, 102, 0.5), s.RGBA(180, 188, 200, 0.62))
	chartGridInk  = s.LightDark(s.Hex("#eeeeee"), s.Hex("#363b45"))
	chartEmpty    = s.LightDark(s.Hex("#f9f9f9"), s.Hex("#2c3038"))
	chartHalo     = s.LightDark(s.RGBA(255, 255, 255, 0.72), s.RGBA(36, 39, 45, 0.82))
	cardShadow    = s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(0, 0, 0, 0.28))
	sectionShadow = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(0, 0, 0, 0.20))

	fillStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	pageStyle = s.Of(fillStyle, s.Background(pageColor))
	cardStyle = s.Of(s.Width(s.Fill), s.Padding(8), s.Background(cardColor), s.Radius(3),
		s.Shadow(s.BoxShadow{X: 1, Y: 1, Blur: 2, Color: cardShadow}))
	noteCardStyle = s.Of(cardStyle, s.Background(noteColor))
	sectionStyle  = s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Background(cardColor), s.Radius(3),
		s.Shadow(s.BoxShadow{X: 1, Y: 1, Blur: 2, Color: sectionShadow}))
	fieldStyle  = s.Of(s.Width(s.Fill), s.Height(34), s.Padding(5, 8), s.Background(cardColor), s.Radius(3))
	labelStyle  = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(titleInk))
	mutedStyle  = s.Of(s.FontSize(12), s.TextColor(mutedInk))
	smallButton = s.Of(s.Padding(5, 10), s.FontSize(12), s.Radius(3))
	rowStyle    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	barStyle    = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 12))

	// A plain data message is a reading, not prose. Keep it prominent and
	// centered in both the dashboard card and the message detail page.
	dataValueStyle = s.Of(s.FontSize(18), s.LineHeight(1.2), s.TextColor(primaryColor),
		s.TextAlign(s.Center), s.Padding(25, 4))
)

// The brand green stays the same in both appearances; neutral surfaces and
// text change together with the window theme. Native controls inherit the
// matching palette through the window context.
func appLightTheme() *mui.Theme {
	t := mui.LightTheme()
	t.Background = s.Hex("#f5f5f5")
	t.Surface = s.Hex("#ffffff")
	t.SurfaceHover = s.Hex("#ededed")
	t.SurfacePressed = s.Hex("#e2e2e2")
	t.Border = s.Hex("#d9d9d9")
	t.Text = s.Hex("#222222")
	t.TextMuted = s.Hex("#777777")
	t.Accent = s.Hex("#3da889")
	t.AccentHover = s.Hex("#34957a")
	t.AccentPressed = s.Hex("#2d836b")
	t.AccentText = s.Hex("#ffffff")
	t.Danger = s.Hex("#D9534F")
	t.Success = s.Hex("#3da889")
	t.Selection = s.RGBA(70, 188, 153, 0.25)
	t.Focus = s.RGBA(70, 188, 153, 0.55)
	t.Scrollbar = s.RGBA(0, 0, 0, 0.28)
	return t
}

func appDarkTheme() *mui.Theme {
	t := mui.DarkTheme()
	t.Background = s.Hex("#17191d")
	t.Surface = s.Hex("#24272d")
	t.SurfaceHover = s.Hex("#2e323a")
	t.SurfacePressed = s.Hex("#383d47")
	t.Border = s.Hex("#3a3f48")
	t.Text = s.Hex("#F0F2F4")
	t.TextMuted = s.Hex("#9BA1AA")
	t.Accent = s.Hex("#46bc99")
	t.AccentHover = s.Hex("#58c9a8")
	t.AccentPressed = s.Hex("#3da889")
	t.AccentText = s.Hex("#ffffff")
	t.Danger = s.Hex("#F16B6B")
	t.Success = s.Hex("#46bc99")
	t.Selection = s.RGBA(70, 188, 153, 0.35)
	t.Focus = s.RGBA(70, 188, 153, 0.65)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.28)
	return t
}

// applyWindowTheme pins the selected appearance, or follows the OS when the
// preference is "system". Every native page calls this from its frame.
func applyWindowTheme(ctx *mui.Context, mode string) {
	switch setting.NormalizeTheme(mode) {
	case setting.ThemeLight:
		ctx.SetTheme(appLightTheme())
	case setting.ThemeDark:
		ctx.SetTheme(appDarkTheme())
	default:
		ctx.SetThemes(appLightTheme(), appDarkTheme())
	}
}

func themeBorderColor(theme string) (s.Color, bool) {
	switch theme {
	case "i":
		return s.Hex("#AAAAAA"), true
	case "s":
		return s.Hex("#4CAF50"), true
	case "w":
		return s.Hex("#FDD835"), true
	case "f":
		return s.Hex("#E91E63"), true
	default:
		return s.RGBA(0, 0, 0, 0), false
	}
}
