package ui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	db "PushMe/internal/models"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var avatarPalette = []string{
	"#EC407A", "#D81B60", "#C2185B",
	"#AB47BC", "#8E24AA", "#7B1FA2",
	"#42A5F5", "#1E88E5", "#1976D2", "#0097A7",
	"#66BB6A", "#43A047", "#388E3C", "#00897B",
	"#FFA726", "#FB8C00", "#F57C00",
	"#7E57C2", "#26C6DA", "#26A69A", "#9CCC65", "#FFCA28", "#8D6E63",
	"#5C6BC0", "#EF5350", "#78909C", "#7CB342", "#FFB300", "#546E7A",
}

func avatarColor(user string) s.Color {
	units := utf16.Encode([]rune(user))
	var hash int32
	for i, c := range units {
		hash = int32(c) + ((hash << 5) - hash) + int32(i*31)
		hash &= 0x7FFFFFFF
	}
	idx := int(hash) % len(avatarPalette)
	if idx < 0 {
		idx = -idx
	}
	return s.Hex(avatarPalette[idx])
}

func avatarDisplay(user, face string) (string, int) {
	text := ""
	if face != "" && !strings.HasPrefix(face, "http") {
		text = face
	} else {
		r, _ := utf8.DecodeRuneInString(user)
		if r != utf8.RuneError {
			text = string(r)
		}
	}
	n := utf8.RuneCountInString(text)
	size := 17
	if n > 4 {
		size = 6
	} else if n > 1 {
		size = 9
	}
	return text, size
}

func avatarView(user, face string, size float32) ui.Element {
	text, fontSize := avatarDisplay(user, face)
	if size != 42 {
		fontSize = int(float64(fontSize) * float64(size) / 42)
		if fontSize < 5 {
			fontSize = 5
		}
	}
	return ui.Box().Style(
		s.Width(size), s.Height(size), s.Radius(size/2), s.Background(avatarColor(user)),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
	).Children(func() {
		if strings.HasPrefix(face, "http://") || strings.HasPrefix(face, "https://") {
			ui.Show(func() bool {
				avatarImages.version.Get()
				return avatarSource(face) != nil
			}, func() {
				ui.Image(func() ui.ImageSource {
					avatarImages.version.Get()
					return avatarSource(face)
				}).Style(s.Width(size), s.Height(size), s.Radius(size/2))
			})
		}
		ui.Text(text).Style(s.FontSize(fontSize), s.TextColor(s.Hex("#FFFFFF")), s.TextAlign(s.Center), s.LineHeight(1))
	})
}

func floatingCircle(icon, tooltip string, onClick func()) ui.Element {
	return floatingCircleMoving(icon, tooltip, 16, onClick)
}

// floatingCircleMoving gives a button its entrance and exit pose. travel is
// how far below its resting slot the button starts and finishes. The old CSS
// stacked every button in the dock's bottom slot and hid the upper ones under
// the last button. On hover their negative margins became positive, so they
// slid out from behind that button; on leave they slid back underneath it.
// Keeping the final slots fixed and moving only the pose reproduces that
// without ever changing the dock's layout.
func floatingCircleMoving(icon, tooltip string, travel float32, onClick func()) ui.Element {
	return floatingCircleDynamicMoving(
		func() string { return icon },
		func() string { return tooltip },
		travel,
		onClick,
	)
}

// floatingCircleDynamicMoving is the reactive form of the floating button.
// It keeps one element while its icon and accessible label follow a signal,
// so a state change does not restart the hover animation.
func floatingCircleDynamicMoving(icon, tooltip func() string, travel float32, onClick func()) ui.Element {
	return floatingCircleDynamicSized(icon, tooltip, travel, 42, 20, onClick)
}

// floatingCircleDynamicSized is the common implementation for floating
// actions. Compact details scale the diameter, glyph and shadow together as
// their content height drops below the 300-DIP reference height.
func floatingCircleDynamicSized(icon, tooltip func() string, travel, diameter, iconSize float32, onClick func()) ui.Element {
	shadowScale := diameter / 42
	return ui.Box().Focusable().Role(ui.RoleButton).Label(tooltip).Tooltip(tooltip).
		Style(s.Width(diameter), s.Height(diameter), s.Radius(diameter/2), s.Background(primaryColor),
			s.Align(s.Center), s.Justify(s.Center), s.Shadow(s.BoxShadow{X: 1 * shadowScale, Y: 2 * shadowScale, Blur: 6 * shadowScale, Color: s.RGBA(0, 0, 0, 0.10)}),
			s.Hover(s.Opacity(0.8)),
			// Both directions use the same pose relative to the resting
			// slot: opacity 0 at the dock's bottom slot, opacity 1 once
			// the button has slid out to its own slot above it.
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}),
			s.Enter(s.Opacity(0), s.Y(travel)), s.Exit(s.Opacity(0), s.Y(travel))).
		OnPointer(keepFloatingHoverDuringPress).
		OnClick(onClick).Children(func() {
		ui.Image(func() ui.ImageSource { return nativeIcon(icon()) }).Style(s.Width(iconSize), s.Height(iconSize))
	})
}

// floatingCountAt uses the same fixed-slot motion as the other upper dock
// buttons. The bottom avatar is painted after it and covers it while it is
// tucked into the bottom slot.
func floatingCountAt(count int, bottom float32) ui.Element {
	return ui.Box().Style(
		s.Width(42), s.Height(42), s.Radius(21), s.Background(primaryColor),
		s.Align(s.Center), s.Justify(s.Center), s.Shadow(s.BoxShadow{X: 1, Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, 0.10)}),
		s.Position(s.Absolute), s.Right(0), s.Bottom(bottom),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}),
		s.Enter(s.Opacity(0), s.Y(bottom)), s.Exit(s.Opacity(0), s.Y(bottom)),
	).Children(func() {
		ui.Text(fmt.Sprintf("%d条\n消息", count)).Style(s.FontSize(10), s.LineHeight(1.15), s.TextAlign(s.Center), s.TextColor(s.Hex("#FFFFFF")))
	})
}

// floatingDockStyle mirrors .float-tools: an absolute bottom-right dock
// that fades in over 500 ms. Its buttons are positioned in stable slots.
func floatingDockStyle(right, bottom float32) s.Attr {
	return s.Of(
		s.Position(s.Absolute), s.Right(right), s.Bottom(bottom), s.Width(42), s.Height(42),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 500 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}),
		s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
	)
}

// floatingDock keeps its bottom button fixed while the buttons above it come
// and go. The open area is a transparent hover surface so crossing a gap
// between buttons does not close the dock; buttons are painted after it and
// therefore remain the hit targets in their own slots.
func floatingDock(right, bottom, openHeight float32, hover *ui.Signal[bool], children func()) ui.Element {
	return floatingDockSized(right, bottom, 42, openHeight, hover, children)
}

// floatingDockSized is the scalable form of floatingDock. Every part of the
// hit area follows the button diameter so the scaled dock stays as easy to
// enter as the full-size one.
func floatingDockSized(right, bottom, diameter, openHeight float32, hover *ui.Signal[bool], children func()) ui.Element {
	style := s.Of(
		s.Position(s.Absolute), s.Right(right), s.Bottom(bottom), s.Width(diameter), s.Height(diameter),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 500 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}),
		s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
	)
	return ui.Box().Style(style).
		OnHover(func(in bool) { setFloatingHover(hover, in) }).Children(func() {
		ui.Show(hover, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Width(diameter), s.Height(openHeight)).Key("hover-area")
		})
		children()
	})
}

// A click on an inactive window activates that window before the button is
// released. Activation can move the pointer's hover target and collapse the
// dock while the primary button is still down. MyGo then drops the click
// because its pressed button has been removed.
//
// Keep the floating visibility signals alive for the duration of a primary
// press. Hover changes that arrive meanwhile are remembered and applied after
// the click callback has had a chance to run on release. Without the deferred
// application the release itself would remove the button before MyGo invokes
// its click callback.
var (
	floatingHoverSignals = make(map[*ui.Signal[bool]]bool)
	floatingPointerDown  bool
)

func setFloatingHover(hover *ui.Signal[bool], in bool) {
	if hover == nil {
		return
	}
	if floatingPointerDown {
		floatingHoverSignals[hover] = in
		if in {
			hover.Set(true)
		}
		return
	}
	delete(floatingHoverSignals, hover)
	hover.Set(in)
}

func keepFloatingHoverDuringPress(ev ui.PointerEvent) {
	if ev.Button != 0 {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		floatingPointerDown = true
	case ui.PointerRelease, ui.PointerCancel:
		if !floatingPointerDown {
			return
		}
		floatingPointerDown = false
		if len(floatingHoverSignals) == 0 {
			return
		}
		ui.Current().Post(flushFloatingHovers)
	}
}

func flushFloatingHovers() {
	if floatingPointerDown {
		return
	}
	for hover, in := range floatingHoverSignals {
		delete(floatingHoverSignals, hover)
		hover.Set(in)
	}
}

// floatingCircleAt places a button in a fixed slot measured from the bottom
// of its dock. An upper button travels the height of its slot: at the start
// of its entrance and the end of its exit it sits exactly in the bottom
// button's slot. The bottom button is painted after it and covers it there,
// just as the last .button-cirle did with z-index: 3 in the web UI.
func floatingCircleAt(icon, tooltip string, bottom float32, onClick func()) ui.Element {
	return floatingCircleMoving(icon, tooltip, bottom, onClick).Style(s.Position(s.Absolute), s.Right(0), s.Bottom(bottom))
}

// floatingCircleDynamicAt places a stateful button in a fixed dock slot.
func floatingCircleDynamicAt(icon, tooltip func() string, bottom float32, onClick func()) ui.Element {
	return floatingCircleDynamicMoving(icon, tooltip, bottom, onClick).Style(s.Position(s.Absolute), s.Right(0), s.Bottom(bottom))
}

// floatingCircleSizedAt places a scaled, statically labelled dock button.
func floatingCircleSizedAt(icon, tooltip string, bottom, diameter, iconSize float32, onClick func()) ui.Element {
	return floatingCircleDynamicSizedAt(
		func() string { return icon }, func() string { return tooltip }, bottom, diameter, iconSize, onClick,
	)
}

// floatingCircleDynamicSizedAt places a scaled, stateful dock button.
func floatingCircleDynamicSizedAt(icon, tooltip func() string, bottom, diameter, iconSize float32, onClick func()) ui.Element {
	return floatingCircleDynamicSized(icon, tooltip, bottom, diameter, iconSize, onClick).
		Style(s.Position(s.Absolute), s.Right(0), s.Bottom(bottom))
}

func shortDate(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	layouts := []string{
		"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02",
		"2006/01/02 15:04:05", "2006/01/02 15:04", "2006/01/02",
		time.RFC3339, "2006-01-02T15:04:05",
	}
	var parsed time.Time
	var ok bool
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, input, time.Local); err == nil {
			parsed, ok = t, true
			break
		}
	}
	if !ok {
		return input
	}
	now := time.Now()
	if parsed.Year() == now.Year() && parsed.Month() == now.Month() && parsed.Day() == now.Day() {
		return parsed.Format("15:04")
	}
	if parsed.Year() == now.Year() {
		return fmt.Sprintf("%d月%d日", parsed.Month(), parsed.Day())
	}
	return parsed.Format("2006-01-02")
}

var markdownEmphasis = regexp.MustCompile(`[#*_` + "`" + `>]+`)

func previewText(m db.Msg) string {
	if m.Content == "" {
		return ""
	}
	content := m.Content
	if m.Type == "html" {
		content = scriptStyle.ReplaceAllString(content, "")
		content = htmlTags.ReplaceAllString(content, "")
	} else if m.Type == "markdown" || m.Type == "markdata" || m.Type == "note" || m.Type == "data" {
		content = scriptStyle.ReplaceAllString(content, "")
		content = htmlTags.ReplaceAllString(content, "")
		content = markdownEmphasis.ReplaceAllString(content, "")
	}
	return strings.TrimSpace(spaces.ReplaceAllString(content, " "))
}

func idString(id uint) string { return strconv.FormatUint(uint64(id), 10) }
