//go:build windows

package platform

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

type cornerTestWndClass struct {
	size, style             uint32
	wndProc                 uintptr
	classExtra, windowExtra int32
	instance, icon, cursor  uintptr
	background              uintptr
	menuName, className     *uint16
	smallIcon               uintptr
}

// TestNativeWindowCornerDragUsesSubclassesAndRadiusCallbacks exercises the
// real Win32 window procedures on a hidden parent with a non-layered child,
// the same arrangement MyGo uses for its native content surface. No desktop
// input is synthesized: the messages are sent directly to that window.
func TestNativeWindowCornerDragUsesSubclassesAndRadiusCallbacks(t *testing.T) {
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
	procSendMessage := user32.NewProc("SendMessageW")

	instance, _, _ := procGetModuleHandle.Call(0)
	var originalSizing []uintptr
	wndProc := windows.NewCallback(func(hwnd, message, wParam, lParam uintptr) uintptr {
		if message == cornerWMSizing {
			// Stand in for MyGo's original procedure. It receives only the
			// sizing gestures the PushMe hook does not consume. A distinct
			// square marks that the original procedure handled the gesture.
			originalSizing = append(originalSizing, wParam)
			rect := (*windowShapeRect)(unsafe.Pointer(lParam))
			rect.right = rect.left + 250
			rect.bottom = rect.top + 250
			return 1
		}
		result, _, _ := procDefWindowProc.Call(hwnd, message, wParam, lParam)
		return result
	})
	className, err := windows.UTF16PtrFromString("PushMeCornerDragTestWindow")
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
		stylePopup        = 0x80000000
		styleChild        = 0x40000000
		styleClipChildren = 0x02000000
	)
	top, _, callErr := procCreateWindow.Call(
		0, uintptr(unsafe.Pointer(className)), 0,
		stylePopup|styleClipChildren, 120, 140, 320, 320,
		0, 0, instance, 0,
	)
	if top == 0 {
		t.Skipf("cannot create a test window on this desktop: %v", callErr)
	}
	defer procDestroyWindow.Call(top)

	staticClass, _ := windows.UTF16PtrFromString("STATIC")
	child, _, callErr := procCreateWindow.Call(
		0, uintptr(unsafe.Pointer(staticClass)), 0,
		styleChild|0x10000000, 8, 0, 304, 304,
		top, 0, instance, 0,
	)
	if child == 0 {
		t.Skipf("cannot create the native content test child: %v", callErr)
	}

	radius := 20
	var applied []int
	getRadius := func() int { return radius }
	setRadius := func(value int) {
		applied = append(applied, value)
		radius = value
	}
	stop, err := InstallWindowCornerRadiusDrag(top, getRadius, setRadius)
	if err != nil {
		t.Fatalf("install native corner drag: %v", err)
	}
	stopped := false
	defer func() {
		if !stopped {
			stop()
		}
	}()
	for _, hwnd := range []uintptr{top, child} {
		if _, ok := cornerDragHooks.Load(hwnd); !ok {
			t.Fatalf("native procedure for hwnd %d was not subclassed", hwnd)
		}
		hook := mustCornerDragHook(t, hwnd)
		if hook.session.beginDrag(cornerHTBottomRight, 0) {
			t.Fatalf("hwnd %d captured the bottom-right corner for a radius drag", hwnd)
		}
		if hook.session.beginDrag(cornerHTTopLeft, 0) {
			t.Fatalf("hwnd %d captured the top-left corner for a radius drag", hwnd)
		}
	}

	// ClientToScreen transforms the zero client point into the top-left corner
	// in screen coordinates.
	origin := windowShapePoint{}
	if ok, _, _ := procWindowShapeClientToScr.Call(top, uintptr(unsafe.Pointer(&origin))); ok == 0 {
		t.Fatal("ClientToScreen failed for the test window")
	}
	screenPoint := func(x, y int32) uintptr {
		return uintptr(uint32(origin.x+x)) | uintptr(uint32(origin.y+y))<<16
	}
	clientPoint := func(x, y int32) uintptr {
		return uintptr(uint32(x)) | uintptr(uint32(y))<<16
	}
	send := func(hwnd, message, wParam, lParam uintptr) uintptr {
		result, _, _ := procSendMessage.Call(hwnd, message, wParam, lParam)
		return result
	}
	for _, hwnd := range []uintptr{top, child} {
		if got := send(hwnd, cornerWMNCHitTest, 0, screenPoint(0, 0)); got != cornerHTTopLeft {
			t.Fatalf("hwnd %d top-left hit code = %d, want %d", hwnd, got, cornerHTTopLeft)
		}
		if got := send(hwnd, cornerWMNCHitTest, 0, screenPoint(319, 319)); got != cornerHTBottomRight {
			t.Fatalf("hwnd %d bottom-right hit code = %d, want %d", hwnd, got, cornerHTBottomRight)
		}
		if got := send(hwnd, cornerWMNCHitTest, 0, screenPoint(150, 0)); got != cornerHTTop {
			t.Fatalf("hwnd %d top-edge hit code = %d, want %d", hwnd, got, cornerHTTop)
		}
		// DefWindowProc answers HTCLIENT for the page itself, while the system
		// static child may answer HTTRANSPARENT. Either nonzero original
		// result proves the hook forwarded the interior point rather than
		// returning a resize code of its own.
		if got := send(hwnd, cornerWMNCHitTest, 0, screenPoint(150, 150)); got != 1 && got != ^uintptr(0) {
			t.Fatalf("hwnd %d page hit code = %d, want the original HTCLIENT/HTTRANSPARENT result", hwnd, got)
		}
	}

	// MyGo keeps the aspect ratio in its original WM_SIZING handler. The hook
	// must accept side drags itself so they resize freely, while forwarding
	// the three normal diagonal corners to the original handler. Bottom-left
	// is reserved for the radius drag and must never resize the window.
	proposed := windowShapeRect{left: 100, top: 100, right: 420, bottom: 460}
	for _, edge := range []uintptr{
		cornerWMSZLeft, cornerWMSZRight, cornerWMSZTop, cornerWMSZBottom, cornerWMSZBottomLeft,
	} {
		originalSizing = nil
		rect := proposed
		got := send(top, cornerWMSizing, edge, uintptr(unsafe.Pointer(&rect)))
		runtime.KeepAlive(&rect)
		if got != 1 || len(originalSizing) != 0 {
			t.Fatalf("WM_SIZING edge %d: result=%d, original calls=%v; want consumed without a constrained resize", edge, got, originalSizing)
		}
		if rect != proposed {
			t.Fatalf("WM_SIZING edge %d changed proposed rectangle from %+v to %+v; edge resizing should stay free", edge, proposed, rect)
		}
	}
	for _, corner := range []uintptr{cornerWMSZTopLeft, cornerWMSZTopRight, cornerWMSZBottomRight} {
		originalSizing = nil
		rect := proposed
		got := send(top, cornerWMSizing, corner, uintptr(unsafe.Pointer(&rect)))
		runtime.KeepAlive(&rect)
		if got != 1 || len(originalSizing) != 1 || originalSizing[0] != corner {
			t.Fatalf("WM_SIZING corner %d: result=%d, original calls=%v; want the original aspect-ratio handler", corner, got, originalSizing)
		}
		if rect.right-rect.left != 250 || rect.bottom-rect.top != 250 {
			t.Fatalf("WM_SIZING corner %d did not reach the original constraint: rectangle=%+v", corner, rect)
		}
	}

	// A bottom-left press on the content child is converted into a radius
	// drag owned by the top-level window. The other corners return native
	// hit codes above but must not enter this radius-drag path. The following
	// mouse messages are what Windows delivers to the captured window.
	start := screenPoint(0, 319)
	if got := send(child, cornerWMNCLButtonDown, cornerHTBottomLeft, start); got != 0 {
		t.Fatalf("bottom-left corner press was not consumed by the native hook: result %d", got)
	}
	send(top, cornerWMMouseMove, 0, clientPoint(40, 279))
	send(top, cornerWMLButtonUp, 0, clientPoint(60, 259))
	want := []int{60, 80}
	if len(applied) != len(want) {
		t.Fatalf("native radius updates = %v, want %v", applied, want)
	}
	for i := range want {
		if applied[i] != want[i] {
			t.Fatalf("native radius updates = %v, want %v", applied, want)
		}
	}
	if radius != 80 {
		t.Fatalf("native drag ended with radius %d, want 80", radius)
	}

	stop()
	stopped = true
	for _, hwnd := range []uintptr{top, child} {
		if _, ok := cornerDragHooks.Load(hwnd); ok {
			t.Fatalf("native procedure for hwnd %d remained subclassed after stop", hwnd)
		}
	}
	if got := send(top, cornerWMNCHitTest, 0, screenPoint(0, 0)); got == cornerHTTopLeft {
		t.Fatalf("restored native procedure still returned the injected corner hit code %d", got)
	}

	// Ordinary rounded windows expose the same client outline to native hit
	// testing, but every edge and corner is an ordinary window resize. In
	// particular the bottom-left corner must reach the original sizing
	// procedure instead of being consumed by the data-detail radius gesture.
	stopFrame, err := InstallWindowRoundedFrame(top, getRadius)
	if err != nil {
		t.Fatalf("install native rounded frame: %v", err)
	}
	frameStopped := false
	defer func() {
		if !frameStopped {
			stopFrame()
		}
	}()
	for _, hwnd := range []uintptr{top, child} {
		if got := send(hwnd, cornerWMNCHitTest, 0, screenPoint(0, 0)); got != cornerHTTopLeft {
			t.Fatalf("rounded frame hwnd %d top-left hit code = %d, want %d", hwnd, got, cornerHTTopLeft)
		}
		if got := send(hwnd, cornerWMNCHitTest, 0, screenPoint(0, 319)); got != cornerHTBottomLeft {
			t.Fatalf("rounded frame hwnd %d bottom-left hit code = %d, want %d", hwnd, got, cornerHTBottomLeft)
		}
		if got := send(hwnd, cornerWMNCHitTest, 0, screenPoint(319, 150)); got != cornerHTRight {
			t.Fatalf("rounded frame hwnd %d right-edge hit code = %d, want %d", hwnd, got, cornerHTRight)
		}
		hook := mustCornerDragHook(t, hwnd)
		if hook.session.radiusDrag || hook.session.beginDrag(cornerHTBottomLeft, 0) {
			t.Fatalf("rounded frame hwnd %d treated its bottom-left corner as a radius drag", hwnd)
		}
	}
	originalSizing = nil
	rect := proposed
	got := send(top, cornerWMSizing, cornerWMSZBottomLeft, uintptr(unsafe.Pointer(&rect)))
	runtime.KeepAlive(&rect)
	if got != 1 || len(originalSizing) != 1 || originalSizing[0] != cornerWMSZBottomLeft {
		t.Fatalf("rounded frame bottom-left WM_SIZING: result=%d original calls=%v, want the native resize handler", got, originalSizing)
	}
	if rect.right-rect.left != 250 || rect.bottom-rect.top != 250 {
		t.Fatalf("rounded frame bottom-left resize did not reach the original sizing procedure: %+v", rect)
	}
	stopFrame()
	frameStopped = true
	for _, hwnd := range []uintptr{top, child} {
		if _, ok := cornerDragHooks.Load(hwnd); ok {
			t.Fatalf("rounded frame hwnd %d remained subclassed after stop", hwnd)
		}
	}
}

// TestNativeWindowFrameMakesClientFillOuterRectangle exercises the real
// resizable frame Windows creates for MyGo. The old MyGo calculation left an
// invisible left, right and bottom border; after installing our hook the
// outer rectangle, and therefore the outline Windows drags, is exactly the
// visible page rectangle. The rounded region installed before the frame
// change must grow with the client too, or it keeps clipping that outer ring.
func TestNativeWindowFrameMakesClientFillOuterRectangle(t *testing.T) {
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

	instance, _, _ := procGetModuleHandle.Call(0)
	wndProc := windows.NewCallback(func(hwnd, message, wParam, lParam uintptr) uintptr {
		result, _, _ := procDefWindowProc.Call(hwnd, message, wParam, lParam)
		return result
	})
	className, err := windows.UTF16PtrFromString("PushMeVisibleFrameTestWindow")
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
		stylePopup        = 0x80000000
		styleCaption      = 0x00C00000
		styleThickFrame   = 0x00040000
		styleClipChildren = 0x02000000
	)
	top, _, callErr := procCreateWindow.Call(
		0, uintptr(unsafe.Pointer(className)), 0,
		stylePopup|styleCaption|styleThickFrame|styleClipChildren, 120, 140, 320, 320,
		0, 0, instance, 0,
	)
	if top == 0 {
		t.Skipf("cannot create a framed test window on this desktop: %v", callErr)
	}
	defer procDestroyWindow.Call(top)

	bounds := func() (windowShapeRect, windowShapeRect) {
		t.Helper()
		var outer, client windowShapeRect
		if ok, _, callErr := procWindowShapeRect.Call(top, uintptr(unsafe.Pointer(&outer))); ok == 0 {
			t.Fatalf("GetWindowRect: %v", callErr)
		}
		if ok, _, callErr := procWindowShapeClientRect.Call(top, uintptr(unsafe.Pointer(&client))); ok == 0 {
			t.Fatalf("GetClientRect: %v", callErr)
		}
		return outer, client
	}
	outerBefore, clientBefore := bounds()
	if outerBefore.right-outerBefore.left <= clientBefore.right-clientBefore.left ||
		outerBefore.bottom-outerBefore.top <= clientBefore.bottom-clientBefore.top {
		t.Skipf("test window has no native resize padding to remove: outer=%+v client=%+v", outerBefore, clientBefore)
	}
	// This is the order used by the app: install the rounded outline while the
	// native frame is still present, then install the visible-frame hook.
	if err := SetWindowCornerRadius(top, 20); err != nil {
		t.Fatalf("set initial rounded region: %v", err)
	}

	stop, err := InstallWindowRoundedFrame(top, func() int { return 20 })
	if err != nil {
		t.Fatalf("install visible rounded frame: %v", err)
	}
	defer stop()

	outer, client := bounds()
	if outer.right-outer.left != client.right-client.left || outer.bottom-outer.top != client.bottom-client.top {
		t.Fatalf("after installing frame hook: outer=%+v client=%+v; want identical width and height", outer, client)
	}
	if outer.right-outer.left != 320 || outer.bottom-outer.top != 320 {
		t.Fatalf("frame hook changed the requested outer size: outer=%+v, want 320×320", outer)
	}
	gdi32 := windows.NewLazySystemDLL("gdi32.dll")
	user32Rgn := windows.NewLazySystemDLL("user32.dll")
	procGetWindowRgn := user32Rgn.NewProc("GetWindowRgn")
	procGetRgnBox := gdi32.NewProc("GetRgnBox")
	rgn, _, _ := procWindowShapeRectRegion.Call(0, 0, 0, 0)
	if rgn == 0 {
		t.Fatal("cannot allocate a probe region for the rounded window")
	}
	defer procWindowShapeDelete.Call(rgn)
	if kind, _, _ := procGetWindowRgn.Call(top, rgn); kind == 0 {
		t.Fatal("rounded window has no window region")
	}
	var box windowShapeRect
	procGetRgnBox.Call(rgn, uintptr(unsafe.Pointer(&box)))
	if box.left != 0 || box.top != 0 || box.right != 320 || box.bottom != 320 {
		t.Fatalf("after installing frame hook: rounded region bounds = (%d,%d)-(%d,%d), want the full (0,0)-(320,320) client",
			box.left, box.top, box.right, box.bottom)
	}
	if got := nativeWindowHitCode(0, 319, int(client.right-client.left), int(client.bottom-client.top), 96, 20); got != cornerHTBottomLeft {
		t.Fatalf("visible bottom-left hit code = %d, want %d", got, cornerHTBottomLeft)
	}
}

func mustCornerDragHook(t *testing.T, hwnd uintptr) *cornerDragHook {
	t.Helper()
	value, ok := cornerDragHooks.Load(hwnd)
	if !ok {
		t.Fatalf("no native corner hook is installed for hwnd %d", hwnd)
	}
	hook, ok := value.(*cornerDragHook)
	if !ok || hook == nil || hook.session == nil {
		t.Fatalf("native corner hook for hwnd %d is incomplete", hwnd)
	}
	return hook
}
