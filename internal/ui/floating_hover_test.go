package ui

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestFloatingButtonKeepsWorkingWhenHoverIsLostDuringPress(t *testing.T) {
	t.Cleanup(func() {
		floatingHoverSignals = make(map[*ui.Signal[bool]]bool)
		floatingPointerDown = false
	})

	hover := ui.NewSignal(false)
	clicks := 0
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(50), s.Height(50)).
			OnHover(func(in bool) { setFloatingHover(hover, in) }).Children(func() {
			ui.Show(hover, func() {
				floatingCircleAt("refresh", "刷新", 0, func() { clicks++ }).Key("refresh")
			})
		})
	}, 100, 100)
	tt.Frame()

	setFloatingHover(hover, true)
	tt.Frame()
	button, ok := tt.Find("刷新")
	if !ok {
		t.Fatal("floating button is not visible after its hover opened")
	}

	tt.PressButton(button.Center(), 0, 1)
	if clicks != 0 {
		t.Fatalf("click callback ran on press: %d", clicks)
	}

	// Activating an inactive native window can deliver this in the middle of
	// a press. The dock must stay mounted until the release is processed.
	setFloatingHover(hover, false)
	tt.Frame()
	if !hover.Get() {
		t.Fatal("hover dropped during the press collapsed the dock")
	}
	if _, ok := tt.Find("刷新"); !ok {
		t.Fatal("floating button was removed before the release")
	}

	tt.ReleaseButton(button.Center(), 0)
	if clicks != 1 {
		t.Fatalf("first press/release click ran %d times, want 1", clicks)
	}
	// The pointer is still over the button, so its hover may legitimately be
	// restored after the click. Leaving must still close the dock normally.
	tt.MoveTo(ui.Point{X: 90, Y: 90})
	if hover.Get() {
		t.Fatal("hover stayed open after the pointer left")
	}
	if _, ok := tt.Find("刷新"); ok {
		t.Fatal("floating button stayed visible after the pointer left")
	}
}
