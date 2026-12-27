//go:build windows

package platform

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestPopupSizingStyleRemovesCaptionAndThickFrame(t *testing.T) {
	const (
		styleCaption    = uintptr(0x00C00000)
		styleThickFrame = uintptr(0x00040000)
		stylePopup      = uintptr(0x80000000)
	)
	original := uintptr(0x02CF0000)
	got := popupSizingStyle(original)
	if got&stylePopup == 0 || got&styleCaption != 0 || got&styleThickFrame != 0 {
		t.Fatalf("popup style = %#x; want WS_POPUP set and WS_CAPTION/WS_THICKFRAME cleared", got)
	}
	preserved := uintptr(0x00020000 | 0x00010000 | 0x00080000 | 0x02000000 | 0x04000000)
	if got&preserved != original&preserved {
		t.Fatalf("popup style = %#x; minimize/maximize/menu/clip bits changed from %#x", got, original)
	}
}

// TestNativeCompactDetailUsesPopupSizingStyle installs the real hook on a
// hidden overlapped window with the same caption and thick frame as a MyGo
// resizable window. Windows clamps a thick-frame window to 136x39 at 100%
// DPI, even when MyGo asks for 32x32. A popup without the thick frame is not
// subject to that clamp, and the hook supplies the compact detail's sizing.
func TestNativeCompactDetailUsesPopupSizingStyle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	user32 := windows.NewLazySystemDLL("user32.dll")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	procRegisterClass := user32.NewProc("RegisterClassExW")
	procUnregisterClass := user32.NewProc("UnregisterClassW")
	procCreateWindow := user32.NewProc("CreateWindowExW")
	procDestroyWindow := user32.NewProc("DestroyWindow")
	procDefWindowProc := user32.NewProc("DefWindowProcW")
	procGetModuleHandle := kernel32.NewProc("GetModuleHandleW")
	procGetWindowLong := user32.NewProc("GetWindowLongPtrW")
	procSetWindowPos := user32.NewProc("SetWindowPos")
	procSendMessage := user32.NewProc("SendMessageW")

	instance, _, _ := procGetModuleHandle.Call(0)
	wndProc := windows.NewCallback(func(hwnd, message, wParam, lParam uintptr) uintptr {
		result, _, _ := procDefWindowProc.Call(hwnd, message, wParam, lParam)
		return result
	})
	className, err := windows.UTF16PtrFromString("PushMeCompactPopupSizingTestWindow")
	if err != nil {
		t.Fatal(err)
	}
	class := cornerTestWndClass{
		size:      uint32(unsafe.Sizeof(cornerTestWndClass{})),
		wndProc:   wndProc,
		instance:  instance,
		className: className,
	}
	if atom, _, callErr := procRegisterClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		t.Skipf("cannot register a test window class on this desktop: %v", callErr)
	}
	defer procUnregisterClass.Call(uintptr(unsafe.Pointer(className)), instance)

	const (
		styleOverlapped = uintptr(0x02CF0000) // WS_OVERLAPPEDWINDOW | WS_CLIPCHILDREN
		stylePopup      = uintptr(0x80000000)
		styleCaption    = uintptr(0x00C00000)
		styleThickFrame = uintptr(0x00040000)
		styleMinimize   = uintptr(0x00020000)
		styleMaximize   = uintptr(0x00010000)
		styleSystemMenu = uintptr(0x00080000)
	)
	top, _, callErr := procCreateWindow.Call(
		0, uintptr(unsafe.Pointer(className)), 0,
		styleOverlapped, 120, 140, 320, 320,
		0, 0, instance, 0,
	)
	if top == 0 {
		t.Skipf("cannot create a test window on this desktop: %v", callErr)
	}
	defer procDestroyWindow.Call(top)

	original, _, _ := procGetWindowLong.Call(top, cornerGWLStyle)
	if original&styleCaption == 0 || original&stylePopup != 0 {
		t.Skipf("test window did not receive an overlapped caption style: %#x", original)
	}
	stop, err := InstallWindowCornerRadiusDragWithMinimum(top, func() int { return 20 }, func(int) {}, 32, 32)
	if err != nil {
		t.Fatalf("install compact detail frame: %v", err)
	}
	stopped := false
	defer func() {
		if !stopped {
			stop()
		}
	}()

	style, _, _ := procGetWindowLong.Call(top, cornerGWLStyle)
	if style&stylePopup == 0 || style&styleCaption != 0 || style&styleThickFrame != 0 {
		t.Fatalf("after install style = %#x; want WS_POPUP with no WS_CAPTION or WS_THICKFRAME", style)
	}
	preserved := styleMinimize | styleMaximize | styleSystemMenu
	if style&preserved != original&preserved {
		t.Fatalf("after install style = %#x; menu/maximize/minimize bits changed from %#x", style, original)
	}

	// The old experiment had to clear WS_THICKFRAME here by hand. The hook now
	// owns that transition, so a plain SetWindowPos must be able to reach 32.
	const swp = cornerSWPNoZOrder | cornerSWPNoActivate
	if ok, _, callErr := procSetWindowPos.Call(top, 0, 120, 140, 320, 320, swp); ok == 0 {
		t.Fatalf("SetWindowPos(320x320): %v", callErr)
	}
	point := func(x, y int) uintptr {
		return uintptr(uint16(int16(x))) | uintptr(uint16(int16(y)))<<16
	}
	// A right-edge press followed by a 300px leftward move asks for 20px,
	// below the 32px minimum. With native thick-frame resizing this was
	// impossible even at 100% DPI.
	procSendMessage.Call(top, cornerWMNCLButtonDown, cornerHTRight, point(440, 300))
	procSendMessage.Call(top, cornerWMMouseMove, 0, point(20, 160))
	procSendMessage.Call(top, cornerWMLButtonUp, 0, point(20, 160))
	var outer, client windowShapeRect
	if ok, _, callErr := procWindowShapeRect.Call(top, uintptr(unsafe.Pointer(&outer))); ok == 0 {
		t.Fatalf("GetWindowRect: %v", callErr)
	}
	if ok, _, callErr := procWindowShapeClientRect.Call(top, uintptr(unsafe.Pointer(&client))); ok == 0 {
		t.Fatalf("GetClientRect: %v", callErr)
	}
	if outer.right-outer.left != 32 || outer.left != 120 ||
		outer.bottom-outer.top != 320 || outer.top != 140 ||
		client.right-client.left != 32 || client.bottom-client.top != 320 {
		t.Fatalf("after right-edge drag below minimum: outer=%+v client=%+v", outer, client)
	}

	// The bottom edge must be able to reach the same 32px floor, anchored at
	// the unchanged top edge.
	procSendMessage.Call(top, cornerWMNCLButtonDown, cornerHTBottom, point(200, 460))
	procSendMessage.Call(top, cornerWMMouseMove, 0, point(10, 10))
	procSendMessage.Call(top, cornerWMLButtonUp, 0, point(10, 10))
	procWindowShapeRect.Call(top, uintptr(unsafe.Pointer(&outer)))
	if outer.right-outer.left != 32 || outer.bottom-outer.top != 32 || outer.left != 120 || outer.top != 140 {
		t.Fatalf("after bottom-edge drag below minimum: outer=%+v", outer)
	}

	// Removing the thick frame must not take away the title bar's maximize
	// action (MyGo calls ShowWindow(SW_MAXIMIZE), which Windows also exposes
	// through WM_SYSCOMMAND). The compact window keeps WS_MAXIMIZEBOX.
	procSendMessage.Call(top, 0x0112, 0xF030, 0) // WM_SYSCOMMAND, SC_MAXIMIZE
	if zoomed, _, _ := procCornerIsZoomed.Call(top); zoomed == 0 {
		t.Fatal("popup compact detail did not maximize")
	}
	procSendMessage.Call(top, 0x0112, 0xF120, 0) // WM_SYSCOMMAND, SC_RESTORE
	if zoomed, _, _ := procCornerIsZoomed.Call(top); zoomed != 0 {
		t.Fatal("popup compact detail did not restore from maximize")
	}

	stop()
	stopped = true
	restored, _, _ := procGetWindowLong.Call(top, cornerGWLStyle)
	if restored != original {
		t.Fatalf("after stop style = %#x; want original %#x", restored, original)
	}
}

func TestResizedWindowRect(t *testing.T) {
	start := windowShapeRect{left: 100, top: 200, right: 300, bottom: 400}
	rect := func(left, top, right, bottom int32) windowShapeRect {
		return windowShapeRect{left: left, top: top, right: right, bottom: bottom}
	}
	cases := []struct {
		name   string
		hit    uintptr
		dx, dy int32
		minW   int
		minH   int
		want   windowShapeRect
	}{
		{"right grows", cornerHTRight, 25, 0, 32, 32, rect(100, 200, 325, 400)},
		{"left grows", cornerHTLeft, -25, 0, 32, 32, rect(75, 200, 300, 400)},
		{"top grows", cornerHTTop, 0, -25, 32, 32, rect(100, 175, 300, 400)},
		{"bottom grows", cornerHTBottom, 0, 25, 32, 32, rect(100, 200, 300, 425)},
		{"right clamps", cornerHTRight, -500, 0, 32, 32, rect(100, 200, 132, 400)},
		{"left clamps", cornerHTLeft, 500, 0, 32, 32, rect(268, 200, 300, 400)},
		{"top clamps", cornerHTTop, 0, 500, 32, 32, rect(100, 368, 300, 400)},
		{"bottom clamps", cornerHTBottom, 0, -500, 32, 32, rect(100, 200, 300, 232)},
		{"top-left keeps square", cornerHTTopLeft, 30, 20, 32, 32, rect(120, 220, 300, 400)},
		{"top-right keeps square", cornerHTTopRight, 30, -20, 32, 32, rect(100, 170, 330, 400)},
		{"bottom-right keeps square", cornerHTBottomRight, -180, -30, 32, 32, rect(100, 200, 270, 370)},
		{"corner clamps to minimum", cornerHTBottomRight, -500, -500, 32, 32, rect(100, 200, 132, 232)},
		{"bottom-left remains radius", cornerHTBottomLeft, 30, -20, 32, 32, start},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resizedWindowRect(start, tc.hit, tc.dx, tc.dy, tc.minW, tc.minH); got != tc.want {
				t.Fatalf("resizedWindowRect = %+v; want %+v", got, tc.want)
			}
		})
	}
	// Free edges may leave a non-square window. A corner gesture then keeps
	// the opposite corner fixed and uses the larger proposed side, matching
	// MyGo's ratio handling when a thick-frame corner was dragged.
	wide := rect(100, 100, 400, 300)
	if got, want := resizedWindowRect(wide, cornerHTBottomRight, 0, 0, 32, 32), rect(100, 100, 400, 400); got != want {
		t.Fatalf("bottom-right from non-square = %+v; want %+v", got, want)
	}
	if got, want := resizedWindowRect(wide, cornerHTTopLeft, 0, 0, 32, 32), rect(100, 0, 400, 300); got != want {
		t.Fatalf("top-left from non-square = %+v; want %+v", got, want)
	}
}
