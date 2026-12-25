package ui

// windowCornerResize is the corner state of one data-message window. It has
// no page control: dragging the native bottom-left corner adjusts this radius
// instead of resizing the window. The state belongs to this window and is
// never saved to settings or shared with another detail window.
type windowCornerResize struct {
	radius int
	// limit is half the shorter side of the visible content. The native
	// region follows the content area rather than the transparent resize
	// padding around it.
	limit int
}

func newWindowCornerResize() *windowCornerResize {
	return &windowCornerResize{
		radius: defaultWindowCornerRadius,
		limit:  compactDetailContentSize / 2,
	}
}

func (c *windowCornerResize) effectiveRadius() int {
	return max(0, min(c.radius, c.limit))
}

// fit keeps the radius valid when native edge resizing changes the window.
// A smaller window can reduce the radius; enlarging it again does not restore
// a radius the user lost to the smaller shape.
func (c *windowCornerResize) fit(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	c.limit = min(width, height) / 2
	if c.radius > c.limit {
		c.radius = c.limit
	}
}

// setRadius returns whether the visible radius changed. Native callers use
// this to avoid rebuilding the window region when a drag has not crossed the
// next DIP.
func (c *windowCornerResize) setRadius(radius int) bool {
	before := c.effectiveRadius()
	c.radius = max(0, min(radius, c.limit))
	return c.effectiveRadius() != before
}
