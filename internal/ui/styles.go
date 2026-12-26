package ui

import (
	s "github.com/egoist/mygo/style"
)

var (
	primaryColor = s.Hex("#46bc99")
	secondary    = s.Hex("#FF6633")
	pageColor    = s.Hex("#f5f5f5")
	cardColor    = s.Hex("#ffffff")
	noteColor    = s.Hex("#FFF8E1")
	noteInk      = s.Hex("#4E342E")
	titleInk     = s.Hex("#000000")
	bodyInk      = s.Hex("#666666")
	dateInk      = s.Hex("#555555")

	fillStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	pageStyle = s.Of(fillStyle, s.Background(pageColor))
	cardStyle = s.Of(s.Width(s.Fill), s.Padding(8), s.Background(cardColor), s.Radius(3),
		s.Shadow(s.BoxShadow{X: 1, Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.10)}))
	noteCardStyle = s.Of(cardStyle, s.Background(noteColor))
	sectionStyle  = s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Background(cardColor), s.Radius(3),
		s.Shadow(s.BoxShadow{X: 1, Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.06)}))
	fieldStyle  = s.Of(s.Width(s.Fill), s.Height(34), s.Padding(5, 8), s.Background(cardColor), s.Radius(3))
	labelStyle  = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#333333")))
	mutedStyle  = s.Of(s.FontSize(12), s.TextColor(s.Hex("#888888")))
	smallButton = s.Of(s.Padding(5, 10), s.FontSize(12), s.Radius(3))
	rowStyle    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	barStyle    = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 12))

	// A plain data message is a reading, not prose. Keep it prominent and
	// centered in both the dashboard card and the message detail page.
	dataValueStyle = s.Of(s.FontSize(18), s.LineHeight(1.2), s.TextColor(primaryColor),
		s.TextAlign(s.Center), s.Padding(25, 4))
)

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
