//go:build windows

package platform

import (
	"unsafe"
)

const (
	cornerWMMoving                  = 0x0216
	windowSnapMonitorDefaultNearest = 2
)

// windowSnapMonitorInfo mirrors MONITORINFO. Its layout must match the native
// structure because GetMonitorInfoW writes directly into it.
type windowSnapMonitorInfo struct {
	size    uint32
	monitor windowSnapRect
	work    windowSnapRect
	flags   uint32
}

var (
	procWindowSnapVisible      = cornerDragUser32.NewProc("IsWindowVisible")
	procWindowSnapIconic       = cornerDragUser32.NewProc("IsIconic")
	procWindowSnapMonitorFrom  = cornerDragUser32.NewProc("MonitorFromRect")
	procWindowSnapMonitorInfoW = cornerDragUser32.NewProc("GetMonitorInfoW")
)

// snapMove adjusts the proposed rectangle in WM_MOVING. Returning the handled
// result from the hook keeps Windows' native move loop and the window's normal
// move/resize notifications intact. The rectangle is in physical screen pixels.
func (s *cornerDragSession) snapMove(lParam uintptr) bool {
	if lParam == 0 {
		return false
	}
	proposed := (*windowShapeRect)(unsafe.Pointer(lParam))
	rect := windowSnapRect(*proposed)
	if rect.right <= rect.left || rect.bottom <= rect.top {
		return false
	}
	insets, ok := windowSnapInsetsFor(s.top)
	if !ok {
		return false
	}
	// Snap what the user sees: the client area. GetWindowRect and the
	// WM_MOVING rectangle include the invisible native resize borders, whose
	// horizontal and vertical widths differ.
	visible := windowSnapVisibleRect(rect, insets)
	peers := make([]windowSnapRect, 0, 4)
	cornerDragHooks.Range(func(key, value any) bool {
		hook := value.(*cornerDragHook)
		// Child content shares its top-level window's hook session. Only
		// top-level windows are snap peers.
		if hook.hwnd != hook.session.top || hook.hwnd == s.top {
			return true
		}
		if visible, _, _ := procWindowSnapVisible.Call(hook.hwnd); visible == 0 {
			return true
		}
		if iconic, _, _ := procWindowSnapIconic.Call(hook.hwnd); iconic != 0 {
			return true
		}
		peer, ok := windowSnapVisibleRectOf(hook.hwnd)
		if !ok {
			return true
		}
		peers = append(peers, peer)
		return true
	})
	dpi := 0
	if value, _, _ := procWindowShapeDPI.Call(s.top); value != 0 {
		dpi = int(value)
	}
	workArea, _ := windowSnapWorkAreaFor(visible)
	snappedVisible, changed := snapWindowRectToWorkArea(visible, peers, workArea, windowSnapDistanceForDPI(dpi))
	if !changed {
		return false
	}
	snappedOuter := windowSnapOuterRect(snappedVisible, insets)
	if snappedOuter == rect {
		return false
	}
	*proposed = windowShapeRect(snappedOuter)
	return true
}

// windowSnapWorkAreaFor returns the work area (the monitor rectangle excluding
// taskbars and other app bars) of the display nearest to rect. Coordinates are
// physical screen pixels, matching the WM_MOVING rectangle.
func windowSnapWorkAreaFor(rect windowSnapRect) (windowSnapRect, bool) {
	monitor, _, _ := procWindowSnapMonitorFrom.Call(uintptr(unsafe.Pointer(&rect)), uintptr(windowSnapMonitorDefaultNearest))
	if monitor == 0 {
		return windowSnapRect{}, false
	}
	info := windowSnapMonitorInfo{size: uint32(unsafe.Sizeof(windowSnapMonitorInfo{}))}
	if ok, _, _ := procWindowSnapMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return windowSnapRect{}, false
	}
	if info.work.right <= info.work.left || info.work.bottom <= info.work.top {
		return windowSnapRect{}, false
	}
	return info.work, true
}

// windowSnapVisibleRectOf returns the window's visible client rectangle in
// physical screen pixels. The window region is set from this rectangle, so
// its edges are the ones a user sees.
func windowSnapVisibleRectOf(hwnd uintptr) (windowSnapRect, bool) {
	var client windowShapeRect
	if ok, _, _ := procWindowShapeClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return windowSnapRect{}, false
	}
	width, height := client.right-client.left, client.bottom-client.top
	if width <= 0 || height <= 0 {
		return windowSnapRect{}, false
	}
	origin := windowShapePoint{}
	if ok, _, _ := procWindowShapeClientToScr.Call(hwnd, uintptr(unsafe.Pointer(&origin))); ok == 0 {
		return windowSnapRect{}, false
	}
	return windowSnapRect{left: origin.x, top: origin.y, right: origin.x + width, bottom: origin.y + height}, true
}

func windowSnapInsetsFor(hwnd uintptr) (windowSnapInsets, bool) {
	var outer windowShapeRect
	if ok, _, _ := procWindowShapeRect.Call(hwnd, uintptr(unsafe.Pointer(&outer))); ok == 0 {
		return windowSnapInsets{}, false
	}
	visible, ok := windowSnapVisibleRectOf(hwnd)
	if !ok {
		return windowSnapInsets{}, false
	}
	outerSnap := windowSnapRect(outer)
	if visible.left < outerSnap.left || visible.top < outerSnap.top ||
		visible.right > outerSnap.right || visible.bottom > outerSnap.bottom {
		return windowSnapInsets{}, false
	}
	return windowSnapInsets{
		left:   visible.left - outerSnap.left,
		top:    visible.top - outerSnap.top,
		right:  outerSnap.right - visible.right,
		bottom: outerSnap.bottom - visible.bottom,
	}, true
}
