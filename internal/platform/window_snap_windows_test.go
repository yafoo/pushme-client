//go:build windows

package platform

import "testing"

func TestWindowSnapWorkAreaForUsesNativeMonitorInfo(t *testing.T) {
	workArea, ok := windowSnapWorkAreaFor(windowSnapRect{left: 0, top: 0, right: 1, bottom: 1})
	if !ok {
		t.Fatal("windowSnapWorkAreaFor() did not return the monitor work area")
	}
	if workArea.right <= workArea.left || workArea.bottom <= workArea.top {
		t.Fatalf("windowSnapWorkAreaFor() returned an invalid work area: %+v", workArea)
	}
}
