package ui

import (
	"testing"

	db "PushMe/internal/models"
)

func TestDataDetailUsesNativeCornersWithoutFloatingGrip(t *testing.T) {
	p, tt, _ := newCompactDetailTester(t, db.Msg{
		ID: 9, Type: "data", Title: "圆角", Content: "内容",
	})
	const oldGripLabel = "拖动调整圆角"
	if got := accessLabelCount(tt, oldGripLabel); got != 0 {
		t.Fatalf("data detail still has %d floating corner grips", got)
	}
	if tt.HasText(oldGripLabel) {
		t.Fatalf("floating corner grip is still drawn: %q", tt.Texts())
	}
	if got := p.corners.effectiveRadius(); got != defaultWindowCornerRadius {
		t.Fatalf("default radius = %d, want %d", got, defaultWindowCornerRadius)
	}

	// A native corner drag arrives as radius changes, not pointer events on a
	// page control. The first call must reach the native setter; repeated
	// moves that round to the same radius must not rebuild the region.
	var applied []int
	p.radiusApplier = func(radius int) { applied = append(applied, radius) }
	p.setCornerRadius(60)
	if got := p.corners.effectiveRadius(); got != 60 {
		t.Fatalf("dragged radius = %d, want 60", got)
	}
	if len(applied) != 1 || applied[0] != 60 {
		t.Fatalf("native radius updates = %v, want [60]", applied)
	}
	p.setCornerRadius(60)
	if len(applied) != 1 {
		t.Fatalf("unchanged radius rebuilt the region: %v", applied)
	}

	p.setCornerRadius(160)
	if got := p.corners.effectiveRadius(); got != 150 {
		t.Fatalf("radius at content limit = %d, want 150 for square 300×300 content", got)
	}
	if got := applied[len(applied)-1]; got != 150 {
		t.Fatalf("native radius at content limit = %d, want 150", got)
	}
	p.setCornerRadius(500)
	if len(applied) != 2 {
		t.Fatalf("radius beyond the limit rebuilt the region again: %v", applied)
	}

	p.setCornerRadius(-20)
	if got := p.corners.effectiveRadius(); got != 0 {
		t.Fatalf("square corner radius = %d, want 0", got)
	}
	if got := applied[len(applied)-1]; got != 0 {
		t.Fatalf("native square radius = %d, want 0", got)
	}
	if got := accessLabelCount(tt, oldGripLabel); got != 0 {
		t.Fatalf("radius changes remounted a floating grip: %d", got)
	}
}

func TestCornerRadiusFitsContentAndIgnoresInvalidDimensions(t *testing.T) {
	corners := newWindowCornerResize()
	corners.fit(compactDetailContentSize, compactDetailContentSize)
	if corners.limit != 150 {
		t.Fatalf("300-DIP window content limit = %d, want 150", corners.limit)
	}
	if !corners.setRadius(160) {
		t.Fatal("raising radius to the content limit was ignored")
	}
	if got := corners.effectiveRadius(); got != 150 {
		t.Fatalf("clamped radius = %d, want 150", got)
	}
	if corners.setRadius(150) {
		t.Fatal("setting the same effective radius reported a change")
	}

	corners.fit(304, 200)
	if got := corners.effectiveRadius(); got != 100 {
		t.Fatalf("shorter resized content radius = %d, want 100", got)
	}
	corners.fit(500, 480)
	if got := corners.effectiveRadius(); got != 100 {
		t.Fatalf("enlarging the window changed radius to %d", got)
	}
	if got := corners.limit; got != 240 {
		t.Fatalf("enlarged content limit = %d, want 240", got)
	}
	corners.fit(0, 0)
	if got := corners.effectiveRadius(); got != 100 {
		t.Fatalf("invalid dimensions changed radius to %d", got)
	}
	if !corners.setRadius(-20) {
		t.Fatal("lowering a positive radius to zero was ignored")
	}
	if got := corners.effectiveRadius(); got != 0 {
		t.Fatalf("negative radius = %d, want 0", got)
	}
	if corners.setRadius(-20) {
		t.Fatal("negative radius below zero reported a change")
	}
}
