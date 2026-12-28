package platform

import "testing"

func TestSnapWindowRect(t *testing.T) {
	rect := func(left, top, right, bottom int32) windowSnapRect {
		return windowSnapRect{left: left, top: top, right: right, bottom: bottom}
	}
	cases := []struct {
		name     string
		moving   windowSnapRect
		peers    []windowSnapRect
		distance int32
		want     windowSnapRect
		changed  bool
	}{
		{
			name: "no peers", moving: rect(100, 100, 300, 250), distance: 12,
			want: rect(100, 100, 300, 250),
		},
		{
			name: "invalid moving rect", moving: rect(100, 100, 100, 250),
			peers: []windowSnapRect{rect(105, 100, 200, 250)}, distance: 12,
			want: rect(100, 100, 100, 250),
		},
		{
			name: "zero distance disables snapping", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(305, 100, 500, 250)}, distance: 0,
			want: rect(100, 100, 300, 250),
		},
		{
			name: "flush right to peer left", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(310, 50, 500, 250)}, distance: 12,
			want: rect(110, 100, 310, 250), changed: true,
		},
		{
			name: "flush left to peer right", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(80, 100, 95, 250)}, distance: 12,
			want: rect(95, 100, 295, 250), changed: true,
		},
		{
			name: "flush right beyond threshold", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(315, 100, 500, 250)}, distance: 12,
			want: rect(100, 100, 300, 250),
		},
		{
			name: "flush right exactly at threshold", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(312, 100, 500, 250)}, distance: 12,
			want: rect(112, 100, 312, 250), changed: true,
		},
		{
			name: "flush right needs vertical overlap", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(305, 300, 500, 450)}, distance: 12,
			want: rect(100, 100, 300, 250),
		},
		{
			name: "diagonal neighbors do not corner snap", moving: rect(100, 100, 200, 200),
			peers: []windowSnapRect{rect(205, 205, 300, 300)}, distance: 12,
			want: rect(100, 100, 200, 200),
		},
		{
			name: "flush bottom to peer top", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(100, 260, 300, 400)}, distance: 12,
			want: rect(100, 110, 300, 260), changed: true,
		},
		{
			name: "flush top to peer bottom", moving: rect(100, 300, 300, 450),
			peers: []windowSnapRect{rect(100, 200, 300, 292)}, distance: 12,
			want: rect(100, 292, 300, 442), changed: true,
		},
		{
			name: "top edges align", moving: rect(100, 112, 300, 250),
			peers: []windowSnapRect{rect(100, 100, 300, 300)}, distance: 12,
			want: rect(100, 100, 300, 238), changed: true,
		},
		{
			name: "bottom edges align", moving: rect(100, 200, 300, 240),
			peers: []windowSnapRect{rect(100, 100, 300, 230)}, distance: 12,
			want: rect(100, 190, 300, 230), changed: true,
		},
		{
			name: "left edges align", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(108, 50, 280, 220)}, distance: 12,
			want: rect(108, 100, 308, 250), changed: true,
		},
		{
			name: "right edges align", moving: rect(100, 100, 300, 250),
			peers: []windowSnapRect{rect(120, 50, 308, 220)}, distance: 12,
			want: rect(108, 100, 308, 250), changed: true,
		},
		{
			name: "flush wins a distance tie over alignment", moving: rect(100, 100, 200, 200),
			peers: []windowSnapRect{rect(210, 100, 260, 200), rect(50, 100, 190, 200)}, distance: 12,
			want: rect(110, 100, 210, 200), changed: true,
		},
		{
			name: "nearest edge wins", moving: rect(100, 100, 200, 200),
			peers: []windowSnapRect{rect(110, 100, 220, 200), rect(50, 100, 194, 200)}, distance: 12,
			want: rect(94, 100, 194, 200), changed: true,
		},
		{
			name: "side flush and top alignment together", moving: rect(100, 112, 200, 212),
			peers: []windowSnapRect{rect(210, 100, 300, 250)}, distance: 12,
			want: rect(110, 100, 210, 200), changed: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := snapWindowRect(tc.moving, tc.peers, tc.distance)
			if got != tc.want || changed != tc.changed {
				t.Fatalf("snapWindowRect() = %+v, %v; want %+v, %v", got, changed, tc.want, tc.changed)
			}
		})
	}
}

func TestSnapWindowRectToWorkAreaEdges(t *testing.T) {
	rect := func(left, top, right, bottom int32) windowSnapRect {
		return windowSnapRect{left: left, top: top, right: right, bottom: bottom}
	}
	workArea := rect(0, 0, 1920, 1040)
	cases := []struct {
		name     string
		moving   windowSnapRect
		peers    []windowSnapRect
		workArea windowSnapRect
		distance int32
		want     windowSnapRect
		changed  bool
	}{
		{
			name: "left edge from inside", moving: rect(8, 200, 308, 400), workArea: workArea, distance: 12,
			want: rect(0, 200, 300, 400), changed: true,
		},
		{
			name: "left edge from outside", moving: rect(-7, 200, 293, 400), workArea: workArea, distance: 12,
			want: rect(0, 200, 300, 400), changed: true,
		},
		{
			name: "right edge from inside", moving: rect(1612, 200, 1912, 400), workArea: workArea, distance: 12,
			want: rect(1620, 200, 1920, 400), changed: true,
		},
		{
			name: "right edge from outside", moving: rect(1626, 200, 1926, 400), workArea: workArea, distance: 12,
			want: rect(1620, 200, 1920, 400), changed: true,
		},
		{
			name: "top edge", moving: rect(300, 9, 500, 209), workArea: workArea, distance: 12,
			want: rect(300, 0, 500, 200), changed: true,
		},
		{
			name: "bottom work area edge above taskbar", moving: rect(300, 835, 500, 1035), workArea: workArea, distance: 12,
			want: rect(300, 840, 500, 1040), changed: true,
		},
		{
			name: "bottom edge from outside", moving: rect(300, 846, 500, 1046), workArea: workArea, distance: 12,
			want: rect(300, 840, 500, 1040), changed: true,
		},
		{
			name: "corner snaps both axes", moving: rect(1712, 832, 1912, 1032), workArea: workArea, distance: 12,
			want: rect(1720, 840, 1920, 1040), changed: true,
		},
		{
			name: "edge beyond threshold", moving: rect(13, 200, 313, 400), workArea: workArea, distance: 12,
			want: rect(13, 200, 313, 400),
		},
		{
			name: "edge exactly at threshold", moving: rect(12, 200, 312, 400), workArea: workArea, distance: 12,
			want: rect(0, 200, 300, 400), changed: true,
		},
		{
			name: "zero distance disables edge snapping", moving: rect(8, 200, 308, 400), workArea: workArea, distance: 0,
			want: rect(8, 200, 308, 400),
		},
		{
			name: "zero work area disables edge snapping", moving: rect(8, 200, 308, 400), distance: 12,
			want: rect(8, 200, 308, 400),
		},
		{
			name: "negative coordinates on another monitor", moving: rect(-1912, 200, -1612, 400),
			workArea: rect(-1920, 0, 0, 1040), distance: 12,
			want: rect(-1920, 200, -1620, 400), changed: true,
		},
		{
			name: "already aligned left is not pulled to right edge", moving: rect(0, 200, 1915, 400),
			workArea: workArea, distance: 12,
			want: rect(0, 200, 1915, 400),
		},
		{
			name: "already aligned right is not pulled to left edge", moving: rect(5, 200, 1920, 400),
			workArea: workArea, distance: 12,
			want: rect(5, 200, 1920, 400),
		},
		{
			name: "nearer peer snap wins over work area edge", moving: rect(8, 200, 208, 400),
			peers: []windowSnapRect{rect(211, 200, 411, 400)}, workArea: workArea, distance: 12,
			want: rect(11, 200, 211, 400), changed: true,
		},
		{
			name: "nearer work area edge wins over peer snap", moving: rect(8, 200, 208, 400),
			peers: []windowSnapRect{rect(218, 200, 418, 400)}, workArea: workArea, distance: 12,
			want: rect(0, 200, 200, 400), changed: true,
		},
		{
			name: "flush neighbor wins tie with work area edge", moving: rect(8, 200, 208, 400),
			peers: []windowSnapRect{rect(216, 200, 416, 400)}, workArea: workArea, distance: 12,
			want: rect(16, 200, 216, 400), changed: true,
		},
		{
			name: "work area edge wins tie with peer edge alignment", moving: rect(8, 200, 208, 400),
			peers: []windowSnapRect{rect(16, 200, 400, 400)}, workArea: workArea, distance: 12,
			want: rect(0, 200, 200, 400), changed: true,
		},
		{
			name: "work area edge and peer snap combine on separate axes", moving: rect(8, 100, 208, 250),
			peers: []windowSnapRect{rect(100, 260, 300, 400)}, workArea: workArea, distance: 12,
			want: rect(0, 110, 200, 260), changed: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := snapWindowRectToWorkArea(tc.moving, tc.peers, tc.workArea, tc.distance)
			if got != tc.want || changed != tc.changed {
				t.Fatalf("snapWindowRectToWorkArea() = %+v, %v; want %+v, %v", got, changed, tc.want, tc.changed)
			}
		})
	}
}

func TestWindowSnapDistanceScalesWithDPI(t *testing.T) {
	for dpi, want := range map[int]int32{0: 12, 96: 12, 120: 15, 144: 18, 192: 24} {
		if got := windowSnapDistanceForDPI(dpi); got != want {
			t.Fatalf("windowSnapDistanceForDPI(%d) = %d, want %d", dpi, got, want)
		}
	}
}

func TestWindowSnapUsesVisibleBoundsInsteadOfInvisibleResizeFrame(t *testing.T) {
	// A frameless resizable window has no top inset on Windows 11, but its
	// left, right and bottom borders are invisible non-client pixels. Snapping
	// outer rectangles leaves an asymmetric visible gap; snapping client
	// rectangles closes it on every side.
	insets := windowSnapInsets{left: 8, top: 0, right: 8, bottom: 8}
	movingOuter := windowSnapRect{left: 100, top: 100, right: 408, bottom: 308}
	movingVisible := windowSnapVisibleRect(movingOuter, insets)
	if want := (windowSnapRect{left: 108, top: 100, right: 400, bottom: 300}); movingVisible != want {
		t.Fatalf("visible moving rect = %+v, want %+v", movingVisible, want)
	}

	t.Run("side by side", func(t *testing.T) {
		peerOuter := windowSnapRect{left: 404, top: 100, right: 704, bottom: 308}
		peerVisible := windowSnapVisibleRect(peerOuter, insets)
		if gap := peerVisible.left - movingVisible.right; gap != 12 {
			t.Fatalf("visible gap before snap = %d, want 12", gap)
		}
		snappedVisible, changed := snapWindowRect(movingVisible, []windowSnapRect{peerVisible}, 12)
		if !changed {
			t.Fatal("side-by-side windows within threshold did not snap")
		}
		if snappedVisible.right != peerVisible.left {
			t.Fatalf("visible right = %d, want flush with peer left %d", snappedVisible.right, peerVisible.left)
		}
		snappedOuter := windowSnapOuterRect(snappedVisible, insets)
		if want := (windowSnapRect{left: 112, top: 100, right: 420, bottom: 308}); snappedOuter != want {
			t.Fatalf("snapped outer rect = %+v, want %+v", snappedOuter, want)
		}
	})

	t.Run("stacked", func(t *testing.T) {
		peerOuter := windowSnapRect{left: 100, top: 306, right: 408, bottom: 514}
		peerVisible := windowSnapVisibleRect(peerOuter, insets)
		if gap := peerVisible.top - movingVisible.bottom; gap != 6 {
			t.Fatalf("visible gap before snap = %d, want 6", gap)
		}
		snappedVisible, changed := snapWindowRect(movingVisible, []windowSnapRect{peerVisible}, 12)
		if !changed {
			t.Fatal("stacked windows within threshold did not snap")
		}
		if snappedVisible.bottom != peerVisible.top {
			t.Fatalf("visible bottom = %d, want flush with peer top %d", snappedVisible.bottom, peerVisible.top)
		}
		snappedOuter := windowSnapOuterRect(snappedVisible, insets)
		if want := (windowSnapRect{left: 100, top: 106, right: 408, bottom: 314}); snappedOuter != want {
			t.Fatalf("snapped outer rect = %+v, want %+v", snappedOuter, want)
		}
	})
}
