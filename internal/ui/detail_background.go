package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// detailBackground is the user's window background choice for a compact
// detail. The zero value is deliberately "default": existing state files did
// not have this field, and default means note paper for a note and the normal
// card surface for every other message type.
type detailBackground string

const (
	detailBackgroundDefault     detailBackground = ""
	detailBackgroundTransparent detailBackground = "transparent"
	detailBackgroundYellow      detailBackground = "yellow"
	detailBackgroundPink        detailBackground = "pink"
	detailBackgroundGreen       detailBackground = "green"
	detailBackgroundBlue        detailBackground = "blue"
	detailBackgroundPurple      detailBackground = "purple"
	detailBackgroundOrange      detailBackground = "orange"
)

type detailBackgroundOption struct {
	Value detailBackground
	// Label and Tooltip are also the accessible name. Short is the visible
	// label, kept to one or two glyphs so it fits the swatch at the minimum
	// dialog width.
	Label    string
	Short    string
	Key      string
	LightHex string
	DarkHex  string
}

// The presets follow familiar sticky-note stationery colors. Each has a
// separate dark-appearance shade so white text stays comfortable on it.
var detailBackgroundOptions = []detailBackgroundOption{
	{Value: detailBackgroundDefault, Label: "默认背景", Short: "默认", Key: "detail-background-default"},
	{Value: detailBackgroundTransparent, Label: "透明背景", Short: "透明", Key: "detail-background-transparent"},
	{Value: detailBackgroundYellow, Label: "黄色背景", Short: "黄", Key: "detail-background-yellow", LightHex: noteColorLight, DarkHex: noteColorDark},
	{Value: detailBackgroundPink, Label: "粉色背景", Short: "粉", Key: "detail-background-pink", LightHex: "#FFD1DC", DarkHex: "#4A2D36"},
	{Value: detailBackgroundGreen, Label: "绿色背景", Short: "绿", Key: "detail-background-green", LightHex: "#C8E6C9", DarkHex: "#263F31"},
	{Value: detailBackgroundBlue, Label: "蓝色背景", Short: "蓝", Key: "detail-background-blue", LightHex: "#BBDEFB", DarkHex: "#243B4D"},
	{Value: detailBackgroundPurple, Label: "紫色背景", Short: "紫", Key: "detail-background-purple", LightHex: "#E1BEE7", DarkHex: "#3C2D48"},
	{Value: detailBackgroundOrange, Label: "橙色背景", Short: "橙", Key: "detail-background-orange", LightHex: "#FFE0B2", DarkHex: "#4B3524"},
}

func normalizeDetailBackground(value detailBackground) detailBackground {
	for _, option := range detailBackgroundOptions {
		if option.Value == value {
			return value
		}
	}
	return detailBackgroundDefault
}

func detailBackgroundColorFor(choice detailBackground, messageType string) s.Color {
	switch normalizeDetailBackground(choice) {
	case detailBackgroundTransparent:
		return s.Transparent
	case detailBackgroundYellow:
		return s.LightDark(s.Hex(noteColorLight), s.Hex(noteColorDark))
	case detailBackgroundPink:
		return s.LightDark(s.Hex("#FFD1DC"), s.Hex("#4A2D36"))
	case detailBackgroundGreen:
		return s.LightDark(s.Hex("#C8E6C9"), s.Hex("#263F31"))
	case detailBackgroundBlue:
		return s.LightDark(s.Hex("#BBDEFB"), s.Hex("#243B4D"))
	case detailBackgroundPurple:
		return s.LightDark(s.Hex("#E1BEE7"), s.Hex("#3C2D48"))
	case detailBackgroundOrange:
		return s.LightDark(s.Hex("#FFE0B2"), s.Hex("#4B3524"))
	default:
		if messageType == "note" {
			return noteColor
		}
		return cardColor
	}
}

func detailBackgroundOptionColor(option detailBackgroundOption, messageType string) s.Color {
	if option.LightHex != "" {
		return s.LightDark(s.Hex(option.LightHex), s.Hex(option.DarkHex))
	}
	return detailBackgroundColorFor(option.Value, messageType)
}

func (p *messagePage) detailBackgroundSelection() detailBackground {
	if p == nil || p.background == nil {
		return detailBackgroundDefault
	}
	return normalizeDetailBackground(p.background.Get())
}

// detailBackgroundColor is read from a dynamic style, so changing the signal
// repaints the page immediately without recreating the window or the WebView.
func (p *messagePage) detailBackgroundColor() s.Color {
	messageType := ""
	if p.msg != nil {
		if m := p.msg.Peek(); m != nil {
			messageType = m.Type
		}
	}
	return detailBackgroundColorFor(p.detailBackgroundSelection(), messageType)
}

func (p *messagePage) setDetailBackground(choice detailBackground) {
	if p == nil {
		return
	}
	choice = normalizeDetailBackground(choice)
	if p.background == nil {
		p.background = ui.NewSignal(choice)
	} else {
		p.background.Set(choice)
	}
	p.saveDetailState(true, true)
}

// moreDialog replaces the old direct-delete dock action. It stays usable in
// the smallest detail by sizing itself to the current page and putting the
// content in a scroll view when there is not enough height for the palette.
func (p *messagePage) moreDialog() {
	if p == nil || p.moreOpen == nil {
		return
	}
	ui.DialogBase(p.moreOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.35)))
		panel.Role(ui.RoleDialog).Label("更多选项").Style(
			s.Dynamic(func() s.Attr {
				size := ui.Current().Size().Get()
				return s.Of(
					s.Width(max(min(float32(300), size.Width-8), 0)),
					s.Height(max(min(float32(208), size.Height-8), 0)),
				)
			}),
			s.Direction(s.Vertical),
			s.Padding(8),
			s.Radius(12),
			s.Background(cardColor),
			s.BorderWidth(1),
			s.BorderColor(borderColor),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.24)}),
		)
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				ui.Text("更多").Style(s.FontSize(15), s.FontWeight(s.Bold), s.LineHeight(1.2), s.TextColor(titleInk))
				ui.Text("窗口背景").Style(s.FontSize(11), s.LineHeight(1.2), s.TextColor(mutedInk))
				ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Wrap(true), s.Gap(5)).Children(func() {
					messageType := ""
					if m := p.msg.Peek(); m != nil {
						messageType = m.Type
					}
					for _, option := range detailBackgroundOptions {
						p.backgroundSwatch(option, messageType)
					}
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(4))
				ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
					ui.Box().Focusable().Role(ui.RoleButton).Label("删除消息").Tooltip("删除消息").Style(
						s.Grow(1),
						s.MinWidth(0.01),
						s.Height(32),
						s.Radius(6),
						s.Background(dangerColor),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Hover(s.Opacity(0.88)),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						p.moreOpen.Set(false)
						p.confirm.Set(true)
					}).Children(func() {
						ui.Text("删除消息").Style(s.FontSize(13), s.FontWeight(s.Medium), s.LineHeight(1.2), s.TextColor(dangerText), s.NoWrap(true))
					})
					ui.Box().Focusable().Role(ui.RoleButton).Label("关闭弹窗").Tooltip("关闭弹窗").Style(
						s.Grow(1),
						s.MinWidth(0.01),
						s.Height(32),
						s.Radius(6),
						s.Background(cardHover),
						s.BorderWidth(1),
						s.BorderColor(borderColor),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Hover(s.Opacity(0.78)),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						p.moreOpen.Set(false)
					}).Children(func() {
						ui.Text("关闭弹窗").Style(s.FontSize(13), s.FontWeight(s.Medium), s.LineHeight(1.2), s.TextColor(titleInk), s.NoWrap(true))
					})
				})
			})
		})
	})
}

func (p *messagePage) backgroundSwatch(option detailBackgroundOption, messageType string) {
	selected := func() bool { return p.detailBackgroundSelection() == option.Value }
	ink := titleInk
	if option.Value == detailBackgroundDefault && messageType == "note" {
		ink = noteInk
	}
	swatch := ui.Box().Key(option.Key).Focusable().Role(ui.RoleButton).
		Label(option.Label).Tooltip(option.Label).Style(
		s.Width(36), s.Height(36), s.Radius(8),
		s.Background(detailBackgroundOptionColor(option, messageType)),
		s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(2),
		s.Dynamic(func() s.Attr {
			if selected() {
				return s.BorderColor(primaryColor)
			}
			return s.BorderColor(borderColor)
		}),
		s.Hover(s.BorderColor(primaryColor)),
		s.Cursor(s.CursorPointer),
	).OnClick(func() {
		p.setDetailBackground(option.Value)
	})
	swatch.Children(func() {
		ui.Text(option.Short).Style(s.FontSize(11), s.FontWeight(s.Medium), s.LineHeight(1), s.TextColor(ink), s.NoWrap(true))
		ui.Show(selected, func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(1), s.Right(1),
				s.Width(11), s.Height(11), s.Radius(6),
				s.Background(primaryColor), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text("✓").Style(s.FontSize(8), s.FontWeight(s.Bold), s.LineHeight(1), s.TextColor(s.Hex("#FFFFFF")))
			})
		})
	})
}
