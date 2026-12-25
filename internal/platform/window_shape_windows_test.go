//go:build windows

package platform

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowShapeRegionSizeScalesAndClampsRadius(t *testing.T) {
	tests := []struct {
		name                  string
		width, height, dpi, r int
		wantDiameter          int
	}{
		{"rounded at 100 percent", 320, 320, 96, 20, 40},
		{"circle", 320, 320, 96, 160, 320},
		{"fractional DPI", 320, 320, 144, 20, 60},
		{"clamped on short side", 320, 240, 96, 200, 240},
		{"zero radius is a plain rectangle", 320, 320, 96, 0, 0},
		{"invalid DPI uses 96", 320, 320, 0, 20, 40},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			width, height, diameter := windowShapeRegionSize(tc.width, tc.height, tc.dpi, tc.r)
			if width != tc.width || height != tc.height || diameter != tc.wantDiameter {
				t.Fatalf("region = %d×%d, ellipse %d; want %d×%d, ellipse %d",
					width, height, diameter, tc.width, tc.height, tc.wantDiameter)
			}
		})
	}
}

func TestWindowShapeRegionUsesVisibleClientBounds(t *testing.T) {
	outer := windowShapeRect{left: 100, top: 200, right: 420, bottom: 520}
	tests := []struct {
		name                     string
		radius, dpi              int
		left, top, right, bottom int
		diameter                 int
	}{
		{"default rounded", 20, 96, 8, 0, 312, 312, 40},
		{"square", 0, 96, 8, 0, 312, 312, 0},
		{"complete ends of visible content", 160, 96, 8, 0, 312, 312, 304},
		{"scaled corner", 20, 144, 8, 0, 312, 312, 60},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			left, top, right, bottom, diameter := windowShapeRegion(
				outer, windowShapePoint{x: 108, y: 200}, 304, 312, tc.dpi, tc.radius,
			)
			if left != tc.left || top != tc.top || right != tc.right || bottom != tc.bottom || diameter != tc.diameter {
				t.Fatalf("region = (%d,%d)-(%d,%d), ellipse %d; want (%d,%d)-(%d,%d), ellipse %d",
					left, top, right, bottom, diameter,
					tc.left, tc.top, tc.right, tc.bottom, tc.diameter)
			}
		})
	}
}

// TestSetWindowCornerRadiusKeepsFullClientBounds guards the actual GDI region,
// not just the requested rectangle: changing the radius must not change the
// visible width or height, including at the square and fully-round ends.
func TestSetWindowCornerRadiusKeepsFullClientBounds(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	user32 := windows.NewLazySystemDLL("user32.dll")
	gdi32 := windows.NewLazySystemDLL("gdi32.dll")
	procRegisterClass := user32.NewProc("RegisterClassExW")
	procUnregisterClass := user32.NewProc("UnregisterClassW")
	procCreateWindow := user32.NewProc("CreateWindowExW")
	procDestroyWindow := user32.NewProc("DestroyWindow")
	procDefWindowProc := user32.NewProc("DefWindowProcW")
	procGetModuleHandle := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
	procGetWindowRgn := user32.NewProc("GetWindowRgn")
	procGetRgnBox := gdi32.NewProc("GetRgnBox")
	procPtInRegion := gdi32.NewProc("PtInRegion")

	instance, _, _ := procGetModuleHandle.Call(0)
	wndProc := windows.NewCallback(func(hwnd, message, wParam, lParam uintptr) uintptr {
		result, _, _ := procDefWindowProc.Call(hwnd, message, wParam, lParam)
		return result
	})
	className, err := windows.UTF16PtrFromString("PushMeWindowShapeTestWindow")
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

	const stylePopup = 0x80000000
	hwnd, _, callErr := procCreateWindow.Call(
		0, uintptr(unsafe.Pointer(className)), 0, stylePopup,
		120, 140, 320, 320, 0, 0, instance, 0,
	)
	if hwnd == 0 {
		t.Skipf("cannot create a test window on this desktop: %v", callErr)
	}
	defer procDestroyWindow.Call(hwnd)

	for _, radius := range []int{0, 1, 20, 80, 160} {
		if err := SetWindowCornerRadius(hwnd, radius); err != nil {
			t.Fatalf("radius %d: %v", radius, err)
		}
		rgn, _, _ := procWindowShapeRectRegion.Call(0, 0, 0, 0)
		if rgn == 0 {
			t.Fatalf("radius %d: cannot allocate a probe region", radius)
		}
		if kind, _, _ := procGetWindowRgn.Call(hwnd, rgn); kind == 0 {
			procWindowShapeDelete.Call(rgn)
			t.Fatalf("radius %d: window has no region", radius)
		}
		var box windowShapeRect
		procGetRgnBox.Call(rgn, uintptr(unsafe.Pointer(&box)))
		if box.left != 0 || box.top != 0 || box.right != 320 || box.bottom != 320 {
			procWindowShapeDelete.Call(rgn)
			t.Fatalf("radius %d: region bounds = (%d,%d)-(%d,%d), want (0,0)-(320,320)",
				radius, box.left, box.top, box.right, box.bottom)
		}
		for _, point := range [][2]int{{160, 0}, {0, 160}, {319, 160}, {160, 319}, {160, 160}} {
			inside, _, _ := procPtInRegion.Call(rgn, uintptr(point[0]), uintptr(point[1]))
			if inside == 0 {
				procWindowShapeDelete.Call(rgn)
				t.Fatalf("radius %d: client pixel (%d,%d) is outside the window", radius, point[0], point[1])
			}
		}
		procWindowShapeDelete.Call(rgn)
	}
}
