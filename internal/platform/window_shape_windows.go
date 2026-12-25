//go:build windows

package platform

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	windowShapeUser32          = windows.NewLazySystemDLL("user32.dll")
	windowShapeGDI32           = windows.NewLazySystemDLL("gdi32.dll")
	procWindowShapeRect        = windowShapeUser32.NewProc("GetWindowRect")
	procWindowShapeDPI         = windowShapeUser32.NewProc("GetDpiForWindow")
	procWindowShapeSetRgn      = windowShapeUser32.NewProc("SetWindowRgn")
	procWindowShapeClientRect  = windowShapeUser32.NewProc("GetClientRect")
	procWindowShapeClientToScr = windowShapeUser32.NewProc("ClientToScreen")
	procWindowShapeRoundRegion = windowShapeGDI32.NewProc("CreateRoundRectRgn")
	procWindowShapeRectRegion  = windowShapeGDI32.NewProc("CreateRectRgn")
	procWindowShapeDelete      = windowShapeGDI32.NewProc("DeleteObject")
)

type windowShapeRect struct {
	left, top, right, bottom int32
}

type windowShapePoint struct {
	x, y int32
}

// SetWindowCornerRadius gives a native window a rounded outline. radius is in
// device-independent pixels. The region always follows the window's client
// rectangle, excluding the transparent native resize frame: zero gives a
// square client region, and a radius of half the shorter client side rounds
// its ends completely. Keeping one rectangle for every radius makes the
// visible width, input bounds and shadow treatment consistent. Windows owns
// the region after a successful SetWindowRgn call.
func SetWindowCornerRadius(hwnd uintptr, radius int) error {
	if hwnd == 0 {
		return errors.New("设置窗口圆角：窗口句柄为空")
	}

	var rect windowShapeRect
	if ok, _, callErr := procWindowShapeRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return fmt.Errorf("读取窗口尺寸失败：%w", callErr)
	}
	var client windowShapeRect
	if ok, _, callErr := procWindowShapeClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return fmt.Errorf("读取窗口内容尺寸失败：%w", callErr)
	}
	width, height := int(client.right-client.left), int(client.bottom-client.top)
	if width <= 0 || height <= 0 || rect.right <= rect.left || rect.bottom <= rect.top {
		return fmt.Errorf("窗口尺寸无效：内容 %d×%d", width, height)
	}
	var origin windowShapePoint
	if ok, _, callErr := procWindowShapeClientToScr.Call(hwnd, uintptr(unsafe.Pointer(&origin))); ok == 0 {
		return fmt.Errorf("读取窗口内容位置失败：%w", callErr)
	}
	dpi := uintptr(96)
	if d, _, _ := procWindowShapeDPI.Call(hwnd); d != 0 {
		dpi = d
	}
	left, top, right, bottom, diameter := windowShapeRegion(rect, origin, width, height, int(dpi), radius)
	var rgn uintptr
	var callErr error
	if diameter == 0 {
		rgn, _, callErr = procWindowShapeRectRegion.Call(uintptr(left), uintptr(top), uintptr(right), uintptr(bottom))
	} else {
		// GDI's rounded-region rasterization drops the final row and column
		// inside the supplied bounds. Extend those bounds by one so a
		// rounded window covers exactly the same client pixels as the
		// zero-radius rectangle, rather than being a pixel narrower.
		right++
		bottom++
		rgn, _, callErr = procWindowShapeRoundRegion.Call(
			uintptr(left), uintptr(top), uintptr(right), uintptr(bottom), uintptr(diameter), uintptr(diameter),
		)
	}
	if rgn == 0 {
		return fmt.Errorf("创建圆角区域失败：%w", callErr)
	}
	if ok, _, callErr := procWindowShapeSetRgn.Call(hwnd, rgn, 1); ok == 0 {
		// The system takes ownership only on success.
		_, _, _ = procWindowShapeDelete.Call(rgn)
		return fmt.Errorf("应用窗口圆角失败：%w", callErr)
	}
	return nil
}

// windowShapeRegion returns the client rectangle in coordinates relative to
// the native window. GetWindowRgn/SetWindowRgn use that outer coordinate
// space, while a client origin and size are in screen and client pixels.
func windowShapeRegion(outer windowShapeRect, clientOrigin windowShapePoint, width, height, dpi, radius int) (left, top, right, bottom, diameter int) {
	left = int(clientOrigin.x - outer.left)
	top = int(clientOrigin.y - outer.top)
	width, height, diameter = windowShapeRegionSize(width, height, dpi, radius)
	return left, top, left + width, top + height, diameter
}

// windowShapeRegionSize converts a DIP radius to physical pixels and limits it
// to half of the content's shorter side. Zero asks for a plain rectangle.
// GDI regions exclude their right and bottom edges, so width and height
// already describe the covered pixel area.
func windowShapeRegionSize(width, height, dpi, radius int) (int, int, int) {
	if dpi <= 0 {
		dpi = 96
	}
	if radius <= 0 {
		return width, height, 0
	}
	r := int(math.Round(float64(radius) * float64(dpi) / 96))
	if limit := min(width, height) / 2; r > limit {
		r = limit
	}
	if r < 1 {
		r = 1
	}
	return width, height, 2 * r
}
