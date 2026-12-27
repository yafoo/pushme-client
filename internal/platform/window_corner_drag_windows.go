//go:build windows

package platform

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Native non-client messages and hit-test results (WinUser.h).
const (
	cornerWMNCHitTest       = 0x0084
	cornerWMNCLButtonDown   = 0x00A1
	cornerWMNCLButtonDblClk = 0x00A3
	cornerWMMouseMove       = 0x0200
	cornerWMLButtonUp       = 0x0202
	cornerWMCaptureChanged  = 0x0215
	cornerWMCancelMode      = 0x001F
	cornerWMNCDestroy       = 0x0082
	cornerWMNCCalcSize      = 0x0083
	cornerWMSizing          = 0x0214

	cornerHTLeft        = 10
	cornerHTRight       = 11
	cornerHTTop         = 12
	cornerHTTopLeft     = 13
	cornerHTTopRight    = 14
	cornerHTBottom      = 15
	cornerHTBottomLeft  = 16
	cornerHTBottomRight = 17

	// WM_SIZING identifies the edge being dragged with a different numbering
	// from the WM_NCHITTEST result above.
	cornerWMSZLeft        = 1
	cornerWMSZRight       = 2
	cornerWMSZTop         = 3
	cornerWMSZTopLeft     = 4
	cornerWMSZTopRight    = 5
	cornerWMSZBottom      = 6
	cornerWMSZBottomLeft  = 7
	cornerWMSZBottomRight = 8

	// The bottom-left native corner is the radius control. The other three
	// corners keep the normal Windows sizing gesture.
	cornerRadiusDragHit = cornerHTBottomLeft

	cornerGWLWndProc   = ^uintptr(3)  // GWLP_WNDPROC = -4
	cornerGWLStyle     = ^uintptr(15) // GWL_STYLE = -16
	cornerGWLExStyle   = ^uintptr(19) // GWL_EXSTYLE = -20
	cornerWSExLayered  = 0x00080000
	cornerWSPopup      = 0x80000000
	cornerWSCaption    = 0x00C00000
	cornerWSThickFrame = 0x00040000

	cornerSWPNoSize       = 0x0001
	cornerSWPNoMove       = 0x0002
	cornerSWPNoZOrder     = 0x0004
	cornerSWPNoActivate   = 0x0010
	cornerSWPFrameChanged = 0x0020

	// A corner has the same diagonal extent as the resize affordance MyGo
	// gives frameless windows. The visible border is deliberately a little
	// narrower, leaving the floating page controls clear of the edge zone.
	cornerResizeCornerDIP = 16
	cornerResizeBorderDIP = 6
)

var (
	cornerDragUser32           = windows.NewLazySystemDLL("user32.dll")
	procCornerFindWindowEx     = cornerDragUser32.NewProc("FindWindowExW")
	procCornerGetWindowLongPtr = cornerDragUser32.NewProc("GetWindowLongPtrW")
	procCornerSetWindowLongPtr = cornerDragUser32.NewProc("SetWindowLongPtrW")
	procCornerCallWindowProc   = cornerDragUser32.NewProc("CallWindowProcW")
	procCornerSendMessage      = cornerDragUser32.NewProc("SendMessageW")
	procCornerDefWindowProc    = cornerDragUser32.NewProc("DefWindowProcW")
	procCornerSetCapture       = cornerDragUser32.NewProc("SetCapture")
	procCornerReleaseCapture   = cornerDragUser32.NewProc("ReleaseCapture")
	procCornerIsZoomed         = cornerDragUser32.NewProc("IsZoomed")
	procCornerIsWindow         = cornerDragUser32.NewProc("IsWindow")
	procCornerSetWindowPos     = cornerDragUser32.NewProc("SetWindowPos")
	procCornerScreenToClient   = cornerDragUser32.NewProc("ScreenToClient")
	procCornerGetClientRect    = cornerDragUser32.NewProc("GetClientRect")
	procCornerGetWindowRect    = cornerDragUser32.NewProc("GetWindowRect")
	cornerDragWndProcCallback  = windows.NewCallback(cornerDragWindowProc)
	cornerDragHooks            sync.Map // HWND -> *cornerDragHook
)

type cornerDragHook struct {
	hwnd    uintptr
	oldProc uintptr
	session *cornerDragSession
}

type cornerDragSession struct {
	top       uintptr
	getRadius func() int
	setRadius func(int)
	// topStyle is the caption-bearing style replaced for compact details.
	// Zero means the window was already a popup and needs no restoration.
	topStyle uintptr
	// radiusDrag marks the compact data-detail gesture. Ordinary rounded
	// windows use the same native hit testing but keep all four corners and
	// every edge as normal window resizing.
	radiusDrag bool
	minWidth   int
	minHeight  int

	dragging    bool
	corner      uintptr
	startX      int32
	startY      int32
	startRadius int

	resizing  bool
	resizeHit uintptr
	startRect windowShapeRect
}

// InstallWindowCornerRadiusDrag gives a frameless window a native bottom-left
// corner that adjusts its radius instead of its size.
//
// The top-level window and its non-layered native content child are
// subclassed. MyGo renders native pages into such a child; after the window
// region follows the client area, that child would otherwise answer every
// hit test as client and hide the visible edges from the native frame. Edges
// are forwarded to the original window procedure, as are the top-left,
// top-right and bottom-right corners, so their resizing remains native. A
// bottom-left press stays on the top-level window and updates the radius until
// the left button is released. getRadius and setRadius run on the UI thread.
// The returned stop function restores the original window procedures.
func InstallWindowCornerRadiusDrag(hwnd uintptr, getRadius func() int, setRadius func(int)) (func(), error) {
	return installWindowCornerRadiusDrag(hwnd, getRadius, setRadius, 32, 32)
}

// InstallWindowCornerRadiusDragWithMinimum is InstallWindowCornerRadiusDrag
// with the compact detail's minimum visible size. The hook implements the
// edge and corner sizing itself because Windows will not let a native thick
// frame shrink below its caption minimum.
func InstallWindowCornerRadiusDragWithMinimum(hwnd uintptr, getRadius func() int, setRadius func(int), minWidth, minHeight int) (func(), error) {
	if minWidth < 1 || minHeight < 1 {
		return nil, errors.New("启用原生圆角拖动：最小尺寸必须为正数")
	}
	return installWindowCornerRadiusDrag(hwnd, getRadius, setRadius, minWidth, minHeight)
}

func installWindowCornerRadiusDrag(hwnd uintptr, getRadius func() int, setRadius func(int), minWidth, minHeight int) (func(), error) {
	if hwnd == 0 {
		return nil, errors.New("启用原生圆角拖动：窗口句柄为空")
	}
	if getRadius == nil || setRadius == nil {
		return nil, errors.New("启用原生圆角拖动：缺少圆角回调")
	}
	if _, loaded := cornerDragHooks.Load(hwnd); loaded {
		return nil, errors.New("启用原生圆角拖动：该窗口已经安装")
	}
	session := &cornerDragSession{
		top: hwnd, getRadius: getRadius, setRadius: setRadius, radiusDrag: true,
		minWidth: minWidth, minHeight: minHeight,
	}
	return session.install(hwnd)
}

// InstallWindowRoundedFrame exposes the visible rounded client outline to
// Windows' native sizing hit test and removes MyGo's transparent resize
// padding from the non-maximized window. The outer rectangle, visible region
// and native drag outline then have the same bounds. Unlike the data-detail
// gesture above, every edge and all four corners retain normal native
// resizing. getRadius runs on the UI thread.
func InstallWindowRoundedFrame(hwnd uintptr, getRadius func() int) (func(), error) {
	if hwnd == 0 {
		return nil, errors.New("启用原生窗口缩放：窗口句柄为空")
	}
	if getRadius == nil {
		return nil, errors.New("启用原生窗口缩放：缺少圆角回调")
	}
	if _, loaded := cornerDragHooks.Load(hwnd); loaded {
		return nil, errors.New("启用原生窗口缩放：该窗口已经安装")
	}
	session := &cornerDragSession{top: hwnd, getRadius: getRadius}
	return session.install(hwnd)
}

func (s *cornerDragSession) install(hwnd uintptr) (func(), error) {
	if err := s.attach(hwnd); err != nil {
		return nil, err
	}
	if s.radiusDrag {
		// Windows enforces a 136x39 minimum on a native thick-frame window
		// regardless of the smaller minimum supplied through
		// WM_GETMINMAXINFO. That is larger than the compact detail's 32x32
		// limit. Keep the maximize/minimize boxes, but use a popup without a
		// thick frame and implement sizing in this hook. Ordinary rounded
		// windows keep their original style and native resizing.
		if err := s.usePopupSizingStyle(hwnd); err != nil {
			s.stop()
			return nil, err
		}
	}
	// Native UI draws into a non-layered direct child. Layered children are
	// MyGo's caption/top-edge overlays and already forward presses to the
	// parent, whose hook handles the corner. WebView-backed messages never
	// install this hook because they do not use the compact rounded frame.
	for child, _, _ := procCornerFindWindowEx.Call(hwnd, 0, 0, 0); child != 0; {
		exStyle, _, _ := procCornerGetWindowLongPtr.Call(child, cornerGWLExStyle)
		if exStyle&cornerWSExLayered == 0 {
			if err := s.attach(child); err != nil {
				s.stop()
				return nil, err
			}
		}
		next, _, _ := procCornerFindWindowEx.Call(hwnd, child, 0, 0)
		if next == child {
			break
		}
		child = next
	}
	// The window was created before this procedure was installed, so ask
	// Windows to calculate its client rectangle again now that the hook can
	// remove the transparent padding.
	_, _, _ = procCornerSetWindowPos.Call(
		hwnd, 0, 0, 0, 0, 0,
		cornerSWPNoSize|cornerSWPNoMove|cornerSWPNoZOrder|cornerSWPNoActivate|cornerSWPFrameChanged,
	)
	// The callers set the rounded outline before installing this hook, while
	// the old native frame still made the client rectangle smaller than the
	// window. Rebuild it now that the client fills the outer rectangle;
	// otherwise the stale region keeps clipping the new left, right and
	// bottom pixels even though Windows reports a full-sized client.
	if err := SetWindowCornerRadius(hwnd, s.getRadius()); err != nil {
		s.stop()
		return nil, fmt.Errorf("启用原生窗口缩放：更新窗口圆角失败：%w", err)
	}
	var once sync.Once
	return func() { once.Do(s.stop) }, nil
}

func (s *cornerDragSession) usePopupSizingStyle(hwnd uintptr) error {
	style, _, callErr := procCornerGetWindowLongPtr.Call(hwnd, cornerGWLStyle)
	if style == 0 {
		return fmt.Errorf("启用紧凑详情缩放：读取窗口样式失败：%w", callErr)
	}
	popupStyle := popupSizingStyle(style)
	if popupStyle == style {
		return nil
	}
	previous, _, callErr := procCornerSetWindowLongPtr.Call(hwnd, cornerGWLStyle, popupStyle)
	if previous == 0 {
		return fmt.Errorf("启用紧凑详情缩放：设置窗口样式失败：%w", callErr)
	}
	s.topStyle = style
	return nil
}

// popupSizingStyle removes the caption and thick frame that make Windows
// impose its 136x39 native sizing floor. The hook still supplies resize hit
// codes and the maximize/minimize boxes remain available.
func popupSizingStyle(style uintptr) uintptr {
	return (style &^ (cornerWSCaption | cornerWSThickFrame)) | cornerWSPopup
}

func (s *cornerDragSession) attach(hwnd uintptr) error {
	oldProc, _, callErr := procCornerSetWindowLongPtr.Call(hwnd, cornerGWLWndProc, cornerDragWndProcCallback)
	if oldProc == 0 {
		return fmt.Errorf("启用原生圆角拖动：设置窗口过程失败：%w", callErr)
	}
	cornerDragHooks.Store(hwnd, &cornerDragHook{hwnd: hwnd, oldProc: oldProc, session: s})
	return nil
}

func (s *cornerDragSession) stop() {
	wasDragging := s.dragging || s.resizing
	s.dragging = false
	s.resizing = false
	if wasDragging {
		_, _, _ = procCornerReleaseCapture.Call()
	}
	cornerDragHooks.Range(func(key, value any) bool {
		hook := value.(*cornerDragHook)
		if hook.session != s {
			return true
		}
		cornerDragHooks.Delete(key)
		if alive, _, _ := procCornerIsWindow.Call(hook.hwnd); alive != 0 {
			if hook.hwnd == s.top && s.topStyle != 0 {
				_, _, _ = procCornerSetWindowLongPtr.Call(hook.hwnd, cornerGWLStyle, s.topStyle)
				_, _, _ = procCornerSetWindowPos.Call(
					hook.hwnd, 0, 0, 0, 0, 0,
					cornerSWPNoSize|cornerSWPNoMove|cornerSWPNoZOrder|cornerSWPNoActivate|cornerSWPFrameChanged,
				)
				s.topStyle = 0
			}
			_, _, _ = procCornerSetWindowLongPtr.Call(hook.hwnd, cornerGWLWndProc, hook.oldProc)
		}
		return true
	})
}

func cornerDragWindowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	value, ok := cornerDragHooks.Load(hwnd)
	if !ok {
		result, _, _ := procCornerDefWindowProc.Call(hwnd, message, wParam, lParam)
		return result
	}
	hook := value.(*cornerDragHook)
	if message == cornerWMNCDestroy {
		cornerDragHooks.Delete(hwnd)
		return callCornerOriginalProc(hook, message, wParam, lParam)
	}
	if result, handled := hook.session.handle(hook, message, wParam, lParam); handled {
		return result
	}
	return callCornerOriginalProc(hook, message, wParam, lParam)
}

func callCornerOriginalProc(hook *cornerDragHook, message, wParam, lParam uintptr) uintptr {
	result, _, _ := procCornerCallWindowProc.Call(hook.oldProc, hook.hwnd, message, wParam, lParam)
	return result
}

func (s *cornerDragSession) handle(hook *cornerDragHook, message, wParam, lParam uintptr) (uintptr, bool) {
	if hook.hwnd == s.top {
		if s.dragging {
			switch message {
			case cornerWMMouseMove:
				s.move(lParam)
				return 0, true
			case cornerWMLButtonUp:
				s.move(lParam)
				s.endDrag()
				return 0, true
			case cornerWMCaptureChanged, cornerWMCancelMode:
				s.dragging = false
				return 0, false
			}
		}
		if s.resizing {
			switch message {
			case cornerWMMouseMove:
				s.resizeMove(lParam)
				return 0, true
			case cornerWMLButtonUp:
				s.resizeMove(lParam)
				s.endResize()
				return 0, true
			case cornerWMCaptureChanged, cornerWMCancelMode:
				s.resizing = false
				return 0, false
			}
		}
		switch message {
		case cornerWMNCCalcSize:
			// MyGo keeps the non-client frame of resizable windows so Windows
			// can run native moving and sizing. It makes that frame transparent
			// around our own rounded client region, which leaves an invisible
			// padding that also becomes the outline Windows drags as a black
			// rectangle. With our own edge hit testing, that padding is not
			// needed: make the client fill the outer rectangle so the drag
			// outline and the visible window have the same bounds. Maximized
			// windows keep MyGo's work-area calculation.
			if wParam != 0 {
				if maximized, _, _ := procCornerIsZoomed.Call(s.top); maximized == 0 {
					return 0, true
				}
			}
		case cornerWMMoving:
			if s.snapMove(lParam) {
				return 1, true
			}
		case cornerWMNCHitTest:
			if hit := s.hitTest(lParam); hit != 0 {
				return hit, true
			}
		case cornerWMNCLButtonDown, cornerWMNCLButtonDblClk:
			if s.radiusDrag && isCornerHit(wParam) && s.beginDrag(wParam, lParam) {
				return 0, true
			}
			if s.beginResize(wParam, lParam) {
				return 0, true
			}
		case cornerWMSizing:
			if !s.radiusDrag {
				return 0, false
			}
			// MyGo's aspect ratio applies to every native sizing gesture.
			// Accept a proposed edge rectangle unchanged so the four sides
			// resize freely. Top-left, top-right and bottom-right still reach
			// the original procedure, which applies the compact page's ratio.
			// Bottom-left belongs to the radius drag, never to a window resize.
			if isFreeSizingEdge(wParam) || wParam == cornerWMSZBottomLeft {
				return 1, true
			}
		}
		return 0, false
	}

	// The native content child covers the visible client. Returning a frame
	// hit code here gives it the normal resize cursor; forwarding the press
	// to the top-level window lets the native resize loop do the work.
	switch message {
	case cornerWMNCHitTest:
		if hit := s.hitTest(lParam); hit != 0 {
			return hit, true
		}
	case cornerWMNCLButtonDown, cornerWMNCLButtonDblClk:
		if s.radiusDrag && isCornerHit(wParam) && s.beginDrag(wParam, lParam) {
			return 0, true
		}
		if isCornerHit(wParam) || isEdgeHit(wParam) {
			result, _, _ := procCornerSendMessage.Call(s.top, message, wParam, lParam)
			return result, true
		}
	}
	return 0, false
}

func isCornerHit(hit uintptr) bool {
	return hit == cornerHTTopLeft || hit == cornerHTTopRight ||
		hit == cornerHTBottomLeft || hit == cornerHTBottomRight
}

func isEdgeHit(hit uintptr) bool {
	return hit == cornerHTLeft || hit == cornerHTRight ||
		hit == cornerHTTop || hit == cornerHTBottom
}

func isFreeSizingEdge(edge uintptr) bool {
	switch edge {
	case cornerWMSZLeft, cornerWMSZRight, cornerWMSZTop, cornerWMSZBottom:
		return true
	default:
		return false
	}
}

func signedMessageCoordinate(value uintptr) int32 {
	return int32(int16(value & 0xffff))
}

func messagePoint(lParam uintptr) windowShapePoint {
	return windowShapePoint{x: signedMessageCoordinate(lParam), y: signedMessageCoordinate(lParam >> 16)}
}

func (s *cornerDragSession) hitTest(lParam uintptr) uintptr {
	if maximized, _, _ := procCornerIsZoomed.Call(s.top); maximized != 0 {
		return 0
	}
	pt := messagePoint(lParam)
	if ok, _, _ := procCornerScreenToClient.Call(s.top, uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return 0
	}
	var client windowShapeRect
	if ok, _, _ := procCornerGetClientRect.Call(s.top, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return 0
	}
	dpi, _, _ := procWindowShapeDPI.Call(s.top)
	return nativeWindowHitCode(
		int(pt.x), int(pt.y), int(client.right-client.left), int(client.bottom-client.top), int(dpi), s.getRadius(),
	)
}

// nativeWindowHitCode maps a point in the visible client area to the native
// frame's resize codes. Corners take priority over edges. Zero means the
// point belongs to the page and must keep the original procedure's result.
// radius is the current rounded outline in DIPs. A curved corner can extend
// far beyond the small square where a square window exposes its corner; the
// grab area must follow that curve or it disappears as the radius grows.
func nativeWindowHitCode(x, y, width, height, dpi, radius int) uintptr {
	if x < 0 || y < 0 || width <= 0 || height <= 0 || x >= width || y >= height {
		return 0
	}
	if dpi <= 0 {
		dpi = 96
	}
	border := max(1, int(math.Round(float64(cornerResizeBorderDIP)*float64(dpi)/96)))
	corner := max(border, int(math.Round(float64(cornerResizeCornerDIP)*float64(dpi)/96)))
	if radius > 0 {
		r := int(math.Round(float64(radius) * float64(dpi) / 96))
		r = max(1, min(r, min(width, height)/2))
		// The rounded outline is the set of points within r of the inner
		// rectangle [r,width-r] × [r,height-r]. Points outside both ranges
		// of that rectangle lie on a corner arc; points outside just one
		// lie on a straight edge. Give the whole visible arc a grab band
		// as deep as the normal corner affordance.
		var dx, dy int
		if x < r {
			dx = r - x
		} else if x > width-r {
			dx = x - (width - r)
		}
		if y < r {
			dy = r - y
		} else if y > height-r {
			dy = y - (height - r)
		}
		if dx > 0 && dy > 0 {
			distance := math.Hypot(float64(dx), float64(dy))
			// GDI rounds its region to whole pixels; allow half a pixel
			// outside the analytic arc so the band has no gaps at joins.
			if distance <= float64(r)+0.5 && float64(r)-distance <= float64(corner) {
				switch {
				case x < r && y < r:
					return cornerHTTopLeft
				case x >= r && y < r:
					return cornerHTTopRight
				case x < r && y >= r:
					return cornerHTBottomLeft
				default:
					return cornerHTBottomRight
				}
			}
		}
	}
	nearLeft, nearRight := x < corner, x >= width-corner
	nearTop, nearBottom := y < corner, y >= height-corner
	switch {
	case nearTop && nearLeft:
		return cornerHTTopLeft
	case nearTop && nearRight:
		return cornerHTTopRight
	case nearBottom && nearLeft:
		return cornerHTBottomLeft
	case nearBottom && nearRight:
		return cornerHTBottomRight
	case x < border:
		return cornerHTLeft
	case x >= width-border:
		return cornerHTRight
	case y < border:
		return cornerHTTop
	case y >= height-border:
		return cornerHTBottom
	default:
		return 0
	}
}

// cornerRadiusDelta maps the movement of a held native corner to a radius
// change in DIPs. Movement inward along the corner's diagonal grows the
// radius; horizontal or vertical movement alone contributes half as much.
// dx and dy are physical pixels on the top-level window's client coordinates.
func cornerRadiusDelta(corner uintptr, dx, dy int32, dpi int) int {
	var diagonal float64
	switch corner {
	case cornerHTTopLeft:
		diagonal = float64(dx+dy) / 2
	case cornerHTTopRight:
		diagonal = float64(-dx+dy) / 2
	case cornerHTBottomLeft:
		diagonal = float64(dx-dy) / 2
	case cornerHTBottomRight:
		diagonal = float64(-dx-dy) / 2
	default:
		return 0
	}
	if dpi <= 0 {
		dpi = 96
	}
	return int(math.Round(diagonal * 96 / float64(dpi)))
}

func (s *cornerDragSession) beginDrag(corner uintptr, lParam uintptr) bool {
	if !s.radiusDrag || s.resizing || corner != cornerRadiusDragHit {
		return false
	}
	if maximized, _, _ := procCornerIsZoomed.Call(s.top); maximized != 0 {
		return false
	}
	pt := messagePoint(lParam)
	s.dragging = true
	s.corner = corner
	s.startX, s.startY = pt.x, pt.y
	s.startRadius = s.getRadius()
	_, _, _ = procCornerSetCapture.Call(s.top)
	return true
}

func (s *cornerDragSession) move(lParam uintptr) {
	if !s.dragging {
		return
	}
	pt := messagePoint(lParam)
	if ok, _, _ := procWindowShapeClientToScr.Call(s.top, uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return
	}
	dpi, _, _ := procWindowShapeDPI.Call(s.top)
	delta := cornerRadiusDelta(s.corner, pt.x-s.startX, pt.y-s.startY, int(dpi))
	s.setRadius(s.startRadius + delta)
}

func (s *cornerDragSession) endDrag() {
	s.dragging = false
	_, _, _ = procCornerReleaseCapture.Call()
}

// beginResize starts our own sizing loop for the compact detail. Windows'
// native loop enforces a 136x39 floor on a thick-frame window, even when the
// requested minimum is smaller. The detail is a popup without a thick frame,
// so its edges and three sizing corners are handled here while the pointer is
// captured. Bottom-left remains the radius control.
func (s *cornerDragSession) beginResize(hit uintptr, lParam uintptr) bool {
	if !s.radiusDrag || s.dragging || hit == cornerRadiusDragHit {
		return false
	}
	if !isCornerHit(hit) && !isEdgeHit(hit) {
		return false
	}
	if maximized, _, _ := procCornerIsZoomed.Call(s.top); maximized != 0 {
		return false
	}
	var rect windowShapeRect
	if ok, _, _ := procCornerGetWindowRect.Call(s.top, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return false
	}
	pt := messagePoint(lParam)
	s.resizing = true
	s.resizeHit = hit
	s.startRect = rect
	s.startX, s.startY = pt.x, pt.y
	_, _, _ = procCornerSetCapture.Call(s.top)
	return true
}

func (s *cornerDragSession) resizeMove(lParam uintptr) {
	if !s.resizing {
		return
	}
	pt := messagePoint(lParam)
	if ok, _, _ := procWindowShapeClientToScr.Call(s.top, uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return
	}
	dpi, _, _ := procWindowShapeDPI.Call(s.top)
	if dpi == 0 {
		dpi = 96
	}
	minWidth := max(1, int(math.Round(float64(s.minWidth)*float64(dpi)/96)))
	minHeight := max(1, int(math.Round(float64(s.minHeight)*float64(dpi)/96)))
	rect := resizedWindowRect(s.startRect, s.resizeHit, pt.x-s.startX, pt.y-s.startY, minWidth, minHeight)
	_, _, _ = procCornerSetWindowPos.Call(
		s.top, 0,
		uintptr(rect.left), uintptr(rect.top), uintptr(rect.right-rect.left), uintptr(rect.bottom-rect.top),
		cornerSWPNoZOrder|cornerSWPNoActivate,
	)
}

func (s *cornerDragSession) endResize() {
	s.resizing = false
	_, _, _ = procCornerReleaseCapture.Call()
}

// resizedWindowRect applies one pointer delta to the rectangle captured when
// the gesture began. Straight edges move independently. The three sizing
// corners keep their opposite corner fixed and preserve a square, just as
// MyGo's native ratio handling did before the thick frame was removed. The
// bottom-left radius gesture never reaches this function.
func resizedWindowRect(start windowShapeRect, hit uintptr, dx, dy int32, minWidth, minHeight int) windowShapeRect {
	left, top, right, bottom := int64(start.left), int64(start.top), int64(start.right), int64(start.bottom)
	width, height := right-left, bottom-top
	minW, minH := int64(max(1, minWidth)), int64(max(1, minHeight))
	deltaX, deltaY := int64(dx), int64(dy)
	switch hit {
	case cornerHTLeft:
		width = max(minW, width-deltaX)
		left = right - width
	case cornerHTRight:
		width = max(minW, width+deltaX)
		right = left + width
	case cornerHTTop:
		height = max(minH, height-deltaY)
		top = bottom - height
	case cornerHTBottom:
		height = max(minH, height+deltaY)
		bottom = top + height
	case cornerHTTopLeft, cornerHTTopRight, cornerHTBottomRight:
		proposedWidth, proposedHeight := width, height
		if hit == cornerHTTopLeft {
			proposedWidth = width - deltaX
		} else {
			proposedWidth = width + deltaX
		}
		if hit == cornerHTTopLeft || hit == cornerHTTopRight {
			proposedHeight = height - deltaY
		} else {
			proposedHeight = height + deltaY
		}
		side := max(minW, minH, proposedWidth, proposedHeight)
		switch hit {
		case cornerHTTopLeft:
			left, top = right-side, bottom-side
		case cornerHTTopRight:
			right, top = left+side, bottom-side
		case cornerHTBottomRight:
			right, bottom = left+side, top+side
		}
	}
	return windowShapeRect{left: int32(left), top: int32(top), right: int32(right), bottom: int32(bottom)}
}
