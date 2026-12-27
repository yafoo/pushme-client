package ui

import (
	"reflect"
	"testing"
)

// fakeDataDetailGeometry records the operations used to restore a window.
// It deliberately has no SetContentSize method: after the frame hook is
// installed, visible bounds are outer bounds and reset must use SetSize.
type fakeDataDetailGeometry struct {
	fullScreen bool
	maximized  bool
	calls      []string
	width      int
	height     int
}

func (f *fakeDataDetailGeometry) IsFullScreen() bool { return f.fullScreen }

func (f *fakeDataDetailGeometry) SetFullScreen(on bool) {
	f.calls = append(f.calls, "SetFullScreen")
	f.fullScreen = on
}

func (f *fakeDataDetailGeometry) IsMaximized() bool { return f.maximized }

func (f *fakeDataDetailGeometry) Unmaximize() {
	f.calls = append(f.calls, "Unmaximize")
	f.maximized = false
}

func (f *fakeDataDetailGeometry) SetSize(width, height int) {
	f.calls = append(f.calls, "SetSize")
	f.width, f.height = width, height
}

func (f *fakeDataDetailGeometry) Center() {
	f.calls = append(f.calls, "Center")
}

func TestResetDataDetailWindowBoundsUsesVisibleOuterSize(t *testing.T) {
	tests := []struct {
		name       string
		fullScreen bool
		maximized  bool
		wantCalls  []string
	}{
		{name: "normal", wantCalls: []string{"SetSize", "Center"}},
		{name: "fullscreen", fullScreen: true, wantCalls: []string{"SetFullScreen", "SetSize", "Center"}},
		{name: "maximized", maximized: true, wantCalls: []string{"Unmaximize", "SetSize", "Center"}},
		{name: "fullscreen and maximized", fullScreen: true, maximized: true, wantCalls: []string{"SetFullScreen", "Unmaximize", "SetSize", "Center"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			win := &fakeDataDetailGeometry{fullScreen: tt.fullScreen, maximized: tt.maximized}
			resetDataDetailWindowBounds(win, compactDetailContentSize)

			if !reflect.DeepEqual(win.calls, tt.wantCalls) {
				t.Fatalf("geometry calls = %v, want %v", win.calls, tt.wantCalls)
			}
			if win.width != compactDetailContentSize || win.height != compactDetailContentSize {
				t.Fatalf("restored outer size = %dx%d, want %dx%d", win.width, win.height, compactDetailContentSize, compactDetailContentSize)
			}
			if win.fullScreen || win.maximized {
				t.Fatalf("window still fullscreen=%v maximized=%v after reset", win.fullScreen, win.maximized)
			}
		})
	}
}
