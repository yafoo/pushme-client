package platform

// windowSnapDistanceDIP is the catch distance on each side of a moving
// window. Native callers convert it to physical pixels for the window's DPI.
const windowSnapDistanceDIP = 12

type windowSnapRect struct {
	left, top, right, bottom int32
}

// windowSnapInsets is the invisible native resize frame around a window's
// visible client rectangle. Windows leaves different amounts of this padding
// on the top, sides and bottom of a frameless resizable window.
type windowSnapInsets struct {
	left, top, right, bottom int32
}

func windowSnapVisibleRect(outer windowSnapRect, insets windowSnapInsets) windowSnapRect {
	return windowSnapRect{
		left:   outer.left + insets.left,
		top:    outer.top + insets.top,
		right:  outer.right - insets.right,
		bottom: outer.bottom - insets.bottom,
	}
}

func windowSnapOuterRect(visible windowSnapRect, insets windowSnapInsets) windowSnapRect {
	return windowSnapRect{
		left:   visible.left - insets.left,
		top:    visible.top - insets.top,
		right:  visible.right + insets.right,
		bottom: visible.bottom + insets.bottom,
	}
}

func windowSnapDistanceForDPI(dpi int) int32 {
	if dpi <= 0 {
		dpi = 96
	}
	return int32(max(1, (windowSnapDistanceDIP*dpi+48)/96))
}

// snapWindowRect aligns the visible rectangle of a window being moved with
// its peers' visible rectangles, without snapping to a monitor edge.
func snapWindowRect(rect windowSnapRect, peers []windowSnapRect, distance int32) (windowSnapRect, bool) {
	return snapWindowRectToWorkArea(rect, peers, windowSnapRect{}, distance)
}

// snapWindowRectToWorkArea aligns the visible rectangle of a window being
// moved with its peers and with the edges of the monitor work area it is on.
// Callers convert native outer rectangles (which include the invisible resize
// frame) to this visible space first. On each axis the nearest target within
// distance wins, measured in physical pixels. A target can put the moving
// window flush beside a peer, align matching edges with a peer, or align an
// edge with the work area. A window already exactly aligned with a work-area
// edge stays on that edge instead of being pulled off it by the opposite edge.
// Ties prefer a flush neighbor over a work-area edge, then a work-area edge
// over a peer edge alignment, then the first peer. Side-by-side neighbors must
// already overlap vertically; stacked neighbors must already overlap
// horizontally. The returned rect is never resized.
func snapWindowRectToWorkArea(rect windowSnapRect, peers []windowSnapRect, workArea windowSnapRect, distance int32) (windowSnapRect, bool) {
	if distance <= 0 || rect.right <= rect.left || rect.bottom <= rect.top {
		return rect, false
	}
	dx := snapAxisDelta(rect, peers, workArea, distance, true)
	dy := snapAxisDelta(rect, peers, workArea, distance, false)
	if dx == 0 && dy == 0 {
		return rect, false
	}
	rect.left += dx
	rect.right += dx
	rect.top += dy
	rect.bottom += dy
	return rect, true
}

func snapAxisDelta(rect windowSnapRect, peers []windowSnapRect, workArea windowSnapRect, distance int32, horizontal bool) int32 {
	var bestDelta int64
	var bestAbsolute int64
	bestAdjacent := false
	found := false
	consider := func(delta int64, adjacent bool) {
		if delta == 0 {
			return
		}
		absolute := delta
		if absolute < 0 {
			absolute = -absolute
		}
		if absolute > int64(distance) {
			return
		}
		if !found || absolute < bestAbsolute || (absolute == bestAbsolute && adjacent && !bestAdjacent) {
			bestDelta, bestAbsolute, bestAdjacent, found = delta, absolute, adjacent, true
		}
	}
	if workArea.right > workArea.left && workArea.bottom > workArea.top {
		var edgeDelta, edgeAbsolute int64
		edgeFound := false
		considerEdge := func(delta int64) {
			absolute := delta
			if absolute < 0 {
				absolute = -absolute
			}
			if !edgeFound || absolute < edgeAbsolute {
				edgeDelta, edgeAbsolute = delta, absolute
				edgeFound = true
			}
		}
		if horizontal {
			considerEdge(int64(workArea.left) - int64(rect.left))
			considerEdge(int64(workArea.right) - int64(rect.right))
		} else {
			considerEdge(int64(workArea.top) - int64(rect.top))
			considerEdge(int64(workArea.bottom) - int64(rect.bottom))
		}
		if edgeAbsolute <= int64(distance) {
			// An exact edge alignment is already a snap result. Do not let
			// the opposite edge (or a peer) pull a wide window away from it.
			if edgeAbsolute == 0 {
				return 0
			}
			// Consider work-area edges before peer edge alignments so they
			// win a distance tie; flush neighbors still replace them on a tie.
			bestDelta, bestAbsolute, bestAdjacent, found = edgeDelta, edgeAbsolute, false, true
		}
	}
	for _, peer := range peers {
		if peer.right <= peer.left || peer.bottom <= peer.top {
			continue
		}
		if horizontal {
			// Only flush horizontal neighbors that already share some height.
			if min(rect.bottom, peer.bottom) > max(rect.top, peer.top) {
				consider(int64(peer.left)-int64(rect.right), true)
				consider(int64(peer.right)-int64(rect.left), true)
			}
			if snapGap(rect.left, rect.right, peer.left, peer.right) <= distance {
				consider(int64(peer.left)-int64(rect.left), false)
				consider(int64(peer.right)-int64(rect.right), false)
			}
		} else {
			// Only flush vertical neighbors that already share some width.
			if min(rect.right, peer.right) > max(rect.left, peer.left) {
				consider(int64(peer.top)-int64(rect.bottom), true)
				consider(int64(peer.bottom)-int64(rect.top), true)
			}
			if snapGap(rect.top, rect.bottom, peer.top, peer.bottom) <= distance {
				consider(int64(peer.top)-int64(rect.top), false)
				consider(int64(peer.bottom)-int64(rect.bottom), false)
			}
		}
	}
	if !found {
		return 0
	}
	return int32(bestDelta)
}

// snapGap is zero for overlapping intervals and the empty distance otherwise.
func snapGap(start, end, peerStart, peerEnd int32) int32 {
	if end < peerStart {
		return peerStart - end
	}
	if peerEnd < start {
		return start - peerEnd
	}
	return 0
}
