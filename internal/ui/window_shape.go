package ui

import (
	"log"

	"PushMe/internal/platform"

	"github.com/egoist/mygo"
)

// newRoundedWindow creates an ordinary PushMe window with the same
// shadowless, borderless outline. Detail windows use newMessagePage instead
// because compact data details can change their radius while being resized.
func newRoundedWindow(opts mygo.WindowOptions) *mygo.Window {
	win := mygo.NewWindow(opts)
	installFixedWindowShape(win)
	return win
}

// installFixedWindowShape applies the default rounded client region to a
// window whose radius does not change. Reapplying it on resize keeps the
// outline on the visible content instead of leaving stale corners or exposing
// the square native frame. Maximized windows use the full work area; restoring
// them brings the rounded outline back.
func installFixedWindowShape(win *mygo.Window) {
	if win == nil {
		return
	}
	apply := func(radius int) {
		if err := platform.SetWindowCornerRadius(win.NativeHandle(), radius); err != nil {
			log.Printf("设置窗口圆角失败: %v", err)
		}
	}
	sync := func() {
		if win.IsMaximized() {
			apply(0)
			return
		}
		apply(defaultWindowCornerRadius)
	}
	sync()
	radius := func() int {
		if win.IsMaximized() {
			return 0
		}
		return defaultWindowCornerRadius
	}
	if _, err := platform.InstallWindowRoundedFrame(win.NativeHandle(), radius); err != nil {
		log.Printf("启用普通窗口原生缩放失败: %v", err)
	}
	win.OnResize(sync)
	win.OnMaximize(func() { apply(0) })
	win.OnUnmaximize(sync)
}
