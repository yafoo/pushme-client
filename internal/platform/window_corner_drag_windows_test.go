//go:build windows

package platform

import "testing"

func TestNativeWindowHitCodeGivesCornersAndEdgesTheirOwnResizeCursor(t *testing.T) {
	tests := []struct {
		name       string
		x, y, w, h int
		dpi        int
		want       uintptr
	}{
		{"top-left corner", 0, 0, 304, 312, 96, cornerHTTopLeft},
		{"inside top-left corner zone", 15, 15, 304, 312, 96, cornerHTTopLeft},
		{"just past corner zone is page", 16, 16, 304, 312, 96, 0},
		{"top-right corner", 303, 0, 304, 312, 96, cornerHTTopRight},
		{"top-right zone starts 16 pixels in", 288, 0, 304, 312, 96, cornerHTTopRight},
		{"top edge outside corners", 150, 0, 304, 312, 96, cornerHTTop},
		{"top edge six pixels deep", 150, 5, 304, 312, 96, cornerHTTop},
		{"below top edge is page", 150, 6, 304, 312, 96, 0},
		{"bottom-left corner", 0, 311, 304, 312, 96, cornerHTBottomLeft},
		{"bottom-right corner", 303, 311, 304, 312, 96, cornerHTBottomRight},
		{"bottom-right zone starts 16 pixels in", 288, 311, 304, 312, 96, cornerHTBottomRight},
		{"right edge outside corners", 303, 150, 304, 312, 96, cornerHTRight},
		{"right edge six pixels deep", 298, 150, 304, 312, 96, cornerHTRight},
		{"left of right band is page", 297, 150, 304, 312, 96, 0},
		{"left edge", 0, 150, 304, 312, 96, cornerHTLeft},
		{"bottom edge", 150, 311, 304, 312, 96, cornerHTBottom},
		{"above bottom band is page", 150, 305, 304, 312, 96, 0},
		{"delete control centre stays page", 261, 269, 304, 312, 96, 0},
		{"scaled corner", 23, 23, 456, 468, 144, cornerHTTopLeft},
		{"scaled corner zone is not page", 23, 100, 456, 468, 144, 0},
		{"scaled left edge", 8, 100, 456, 468, 144, cornerHTLeft},
		{"outside left", -1, 100, 304, 312, 96, 0},
		{"outside right", 304, 100, 304, 312, 96, 0},
		{"outside bottom", 100, 312, 304, 312, 96, 0},
		{"invalid size", 0, 0, 0, 312, 96, 0},
		{"invalid dpi falls back to 96", 15, 15, 304, 312, 0, cornerHTTopLeft},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := nativeWindowHitCode(tc.x, tc.y, tc.w, tc.h, tc.dpi, 0); got != tc.want {
				t.Fatalf("hit code at (%d,%d) in %d×%d = %d, want %d", tc.x, tc.y, tc.w, tc.h, got, tc.want)
			}
		})
	}
}

func TestNativeWindowHitCodeFollowsCurvedCornersAsRadiusGrows(t *testing.T) {
	tests := []struct {
		name        string
		x, y, w, h  int
		dpi, radius int
		want        uintptr
	}{
		{"rounded corner keeps its grab area inside the arc", 20, 280, 304, 312, 96, 80, cornerHTBottomLeft},
		{"inside that arc is still page", 20, 250, 304, 312, 96, 80, 0},
		{"deeper along the bottom-left arc", 50, 290, 304, 312, 96, 80, cornerHTBottomLeft},
		{"bottom-right arc", 280, 288, 304, 312, 96, 80, cornerHTBottomRight},
		{"top-left arc", 30, 20, 304, 312, 96, 80, cornerHTTopLeft},
		{"top-left arc joins the straight top", 50, 10, 304, 312, 96, 80, cornerHTTopLeft},
		{"beyond the arc grab band is page", 30, 45, 304, 312, 96, 80, 0},
		{"middle remains page", 50, 50, 304, 312, 96, 80, 0},
		{"straight top between arcs stays a resize edge", 150, 1, 304, 312, 96, 80, cornerHTTop},
		{"straight bottom between arcs stays a resize edge", 150, 310, 304, 312, 96, 80, cornerHTBottom},
		{"straight left between arcs stays a resize edge", 1, 150, 304, 312, 96, 80, cornerHTLeft},
		{"straight right between arcs stays a resize edge", 303, 156, 304, 312, 96, 80, cornerHTRight},
		{"maximum radius still exposes the top-left arc", 150, 0, 304, 312, 96, 152, cornerHTTopLeft},
		{"maximum radius top-right arc", 298, 140, 304, 312, 96, 152, cornerHTTopRight},
		{"maximum radius bottom-right arc", 230, 280, 304, 312, 96, 152, cornerHTBottomRight},
		{"maximum radius top-left arc at the left edge", 2, 140, 304, 312, 96, 152, cornerHTTopLeft},
		{"maximum radius bottom-left arc at the left edge", 2, 172, 304, 312, 96, 152, cornerHTBottomLeft},
		{"maximum radius centre is page", 152, 156, 304, 312, 96, 152, 0},
		{"radius is converted from DIPs at high DPI", 45, 15, 456, 468, 144, 40, cornerHTTopLeft},
		{"radius is capped like the native outline", 150, 0, 304, 312, 96, 400, cornerHTTopLeft},
		{"invalid dpi uses the normal border", 20, 280, 304, 312, 0, 80, cornerHTBottomLeft},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := nativeWindowHitCode(tc.x, tc.y, tc.w, tc.h, tc.dpi, tc.radius); got != tc.want {
				t.Fatalf("hit code at (%d,%d) in %d×%d, radius %d = %d, want %d", tc.x, tc.y, tc.w, tc.h, tc.radius, got, tc.want)
			}
		})
	}
}

func TestCornerRadiusDeltaProjectsEachCornerDiagonalAndScalesDPI(t *testing.T) {
	tests := []struct {
		name        string
		corner      uintptr
		dx, dy, dpi int32
		want        int
	}{
		{"top-left inward", cornerHTTopLeft, 40, 40, 96, 40},
		{"top-right inward", cornerHTTopRight, -40, 40, 96, 40},
		{"bottom-left inward", cornerHTBottomLeft, 40, -40, 96, 40},
		{"bottom-right inward", cornerHTBottomRight, -40, -40, 96, 40},
		{"bottom-right outward clamps later", cornerHTBottomRight, 40, 40, 96, -40},
		{"horizontal movement is half speed", cornerHTBottomLeft, 40, 0, 96, 20},
		{"vertical movement is half speed", cornerHTTopRight, 0, 40, 96, 20},
		{"physical pixels at 150 percent", cornerHTBottomRight, -60, -60, 144, 40},
		{"fractional result rounds", cornerHTTopLeft, 5, 0, 96, 3},
		{"invalid dpi falls back to 96", cornerHTTopLeft, 40, 40, 0, 40},
		{"edge is not a radius gesture", cornerHTRight, -40, 0, 96, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := cornerRadiusDelta(tc.corner, tc.dx, tc.dy, int(tc.dpi)); got != tc.want {
				t.Fatalf("radius delta = %d, want %d", got, tc.want)
			}
		})
	}
}
