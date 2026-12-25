package ui

import (
	"fmt"
	"image/color"
	"slices"
	"testing"
	"time"

	db "PushMe/internal/models"

	"github.com/egoist/mygo/ui"
)

func newGroupPageForTest() *userPage {
	date := time.Now().Format("2006-01-02 15:04:05")
	list := make([]db.Msg, 10)
	for i := range list {
		list[i] = db.Msg{
			ID: uint(i + 1), Title: fmt.Sprintf("row-%02d", i+1), Content: "preview text",
			Date: date, Type: "text",
		}
	}
	return &userPage{
		user:       "风景",
		face:       ui.NewSignal(""),
		messages:   ui.NewSignalFunc(list, slices.Equal),
		count:      ui.NewSignal(len(list)),
		hasMore:    ui.NewSignal(true),
		confirm:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
}

// The button follows the last row's own 8px bottom gap with another 7px.
// Its bottom keeps the same 15px distance to the window edge. The avatar is
// floating UI, so it paints over the button's right edge without pushing the
// scrolled content upward.
func TestGroupLoadMoreKeepsEqualGapsAndLetsAvatarFloatOverIt(t *testing.T) {
	p := newGroupPageForTest()
	tt := ui.NewTester(p.view, 316, 539)
	tt.Frame()
	tt.Scroll(ui.Point{X: 150, Y: 250}, 0, 3000)
	tt.Advance(600 * time.Millisecond)

	button, ok := tt.Find("加载更多")
	if !ok {
		t.Fatal("group page did not render the load-more button")
	}
	img := tt.Image()
	// At x=100 the last card is clear of text and the button is clear of its
	// centered label, so a white-to-green transition measures the real gap.
	cardBottom := -1
	for y := int(button.Y) - 1; y >= 0; y-- {
		c := img.RGBAAt(100, y)
		if c.R == 255 && c.G == 255 && c.B == 255 {
			cardBottom = y
			break
		}
	}
	if cardBottom < 0 {
		t.Fatal("could not find the last message card above load-more")
	}
	topGap := int(button.Y) - (cardBottom + 1)
	if topGap != 15 {
		t.Fatalf("gap from last card to load-more = %dpx, want 15px (button %+v, last white row %d)", topGap, button, cardBottom)
	}

	if bottomGap := 539 - int(button.Y+button.H); bottomGap != 15 {
		t.Fatalf("space below load-more = %dpx, want 15px without reserving space for the floating avatar; button %+v", bottomGap, button)
	}
	if got := img.RGBAAt(200, 520); !(got.G > 150 && int(got.G) > int(got.R)+40) {
		t.Fatalf("expected load-more button to extend behind the floating avatar at (200,520), got %#v", got)
	}
	if got := img.RGBAAt(280, 520); got.R != 171 || got.G != 71 || got.B != 188 {
		t.Fatalf("expected the floating avatar to paint over the button at (280,520), got %#v", got)
	}
}

func groupGreenRuns(tt *ui.Tester) [][2]int {
	var runs [][2]int
	img := tt.Image()
	for y := 350; y < 525; y++ {
		c := img.RGBAAt(265, y)
		if c.G > 150 && int(c.G) > int(c.R)+40 {
			if len(runs) == 0 || y > runs[len(runs)-1][1]+1 {
				runs = append(runs, [2]int{y, y})
			} else {
				runs[len(runs)-1][1] = y
			}
		}
	}
	return runs
}

// The group page has the same two-stage dock as the home page, but its bottom
// anchor is the user's avatar and its first upper tool is the message count.
// Both tools must emerge from behind the avatar and return behind it; neither
// the avatar nor the tools may jump to a new resting place.
func TestGroupDockToolsRiseFromBehindFixedAvatar(t *testing.T) {
	p := newGroupPageForTest()
	// Keep the page's load-more button from being mistaken for a dock tool
	// when scanning for the primary-color circles above the avatar.
	p.hasMore.Set(false)
	tt := ui.NewTester(p.view, 316, 539)
	tt.Frame()
	p.pageHover.Set(true)
	tt.Advance(600 * time.Millisecond)

	if got := groupGreenRuns(tt); len(got) != 0 {
		t.Fatalf("closed group dock shows green tools before hover: %v", got)
	}
	type corePixel struct {
		x, y int
		c    color.RGBA
	}
	var core []corePixel
	img := tt.Image()
	for y := 488; y <= 518; y++ {
		for x := 265; x <= 295; x++ {
			if (x-280)*(x-280)+(y-503)*(y-503) <= 15*15 {
				core = append(core, corePixel{x, y, img.RGBAAt(x, y)})
			}
		}
	}
	avatarIntact := func() bool {
		img := tt.Image()
		for _, p := range core {
			if c := img.RGBAAt(p.x, p.y); c != p.c {
				return false
			}
		}
		return true
	}
	if !avatarIntact() {
		t.Fatal("avatar was not visible at its bottom slot before opening the dock")
	}

	p.toolsHover.Set(true)
	tt.Advance(time.Millisecond)
	if got := groupGreenRuns(tt); len(got) != 0 {
		t.Fatalf("group tools visible away from the avatar slot at entrance start: %v", got)
	}
	if !avatarIntact() {
		t.Fatal("avatar changed when the group tools started behind it")
	}

	tt.Advance(30 * time.Millisecond)
	early := groupGreenRuns(tt)
	if len(early) == 0 || early[0][0] >= 482 {
		t.Fatalf("group tools did not emerge above the avatar at y=482: early=%v", early)
	}
	if !avatarIntact() {
		t.Fatalf("group tools painted over the fixed avatar while emerging: early=%v", early)
	}

	tt.Advance(270 * time.Millisecond)
	final := groupGreenRuns(tt)
	if len(final) != 2 {
		t.Fatalf("open group dock runs = %v, want the delete button and message count", final)
	}
	if early[0][0] <= final[0][0] {
		t.Fatalf("entrance did not rise all the way to the resting slots: early=%v final=%v", early, final)
	}
	if final[0][1] >= final[1][0] || !avatarIntact() {
		t.Fatalf("open group dock is not stacked above the avatar: final=%v", final)
	}

	p.toolsHover.Set(false)
	tt.Advance(30 * time.Millisecond)
	leaving := groupGreenRuns(tt)
	if len(leaving) == 0 || leaving[0][0] <= final[0][0] {
		t.Fatalf("exit did not move the group tools downward from their resting slots: open=%v leaving=%v", final, leaving)
	}
	if !avatarIntact() {
		t.Fatalf("leaving group tools painted over the avatar: open=%v leaving=%v", final, leaving)
	}

	tt.Advance(30 * time.Millisecond)
	passing := groupGreenRuns(tt)
	if len(passing) == 0 || passing[0][0] <= leaving[0][0] {
		t.Fatalf("group tools stopped descending too early: open=%v passing=%v", final, passing)
	}
	if !avatarIntact() {
		t.Fatalf("passing group tools painted over the avatar: open=%v passing=%v", final, passing)
	}

	tt.Advance(40 * time.Millisecond)
	if got := groupGreenRuns(tt); len(got) != 0 {
		t.Fatalf("group tools still protruded after reaching the avatar: open=%v tucked=%v", final, got)
	}
	if !avatarIntact() {
		t.Fatal("avatar changed as the group tools disappeared underneath it")
	}

	tt.Advance(250 * time.Millisecond)
	if got := groupGreenRuns(tt); len(got) != 0 || !avatarIntact() {
		t.Fatalf("exit left wrong group dock state: runs=%v", got)
	}
}

// Leaving the avatar for either upper tool crosses transparent gaps. The
// dock's hover surface must keep it open across those gaps, and leaving the
// dock must close it without moving the avatar.
func TestGroupDockHoverCrossesGapsAndClosesOnLeave(t *testing.T) {
	p := newGroupPageForTest()
	p.hasMore.Set(false)
	tt := ui.NewTester(p.view, 316, 539)
	tt.Frame()
	tt.MoveTo(ui.Point{X: 280, Y: 503})
	tt.Advance(600 * time.Millisecond)
	if !p.pageHover.Get() || !p.toolsHover.Get() {
		t.Fatalf("hovering the group avatar: page=%v dock=%v", p.pageHover.Get(), p.toolsHover.Get())
	}
	open := groupGreenRuns(tt)
	if len(open) != 2 {
		t.Fatalf("hovering the avatar shows runs %v, want the delete button and message count", open)
	}

	// The gaps between the avatar, count and delete slots.
	for _, y := range []float32{478, 428} {
		tt.MoveTo(ui.Point{X: 280, Y: y})
		tt.Advance(16 * time.Millisecond)
		if !p.toolsHover.Get() {
			t.Fatalf("pointer at group dock gap y=%v closed the dock", y)
		}
	}
	for _, y := range []float32{453, 403} {
		tt.MoveTo(ui.Point{X: 280, Y: y})
		tt.Advance(16 * time.Millisecond)
		if !p.toolsHover.Get() {
			t.Fatalf("pointer at group tool y=%v closed the dock", y)
		}
	}

	tt.MoveTo(ui.Point{X: 150, Y: 450})
	tt.Advance(400 * time.Millisecond)
	if p.toolsHover.Get() {
		t.Fatal("group dock stayed open after the pointer left it")
	}
	if got := groupGreenRuns(tt); len(got) != 0 {
		t.Fatalf("closed group dock still shows tools: %v", got)
	}
	tt.MoveTo(ui.Point{X: 280, Y: 503})
	tt.Advance(350 * time.Millisecond)
	if !p.toolsHover.Get() {
		t.Fatal("group dock did not reopen on re-entry to the avatar")
	}
	tt.MoveTo(ui.Point{X: 280, Y: 388})
	tt.Advance(350 * time.Millisecond)
	if !p.toolsHover.Get() {
		t.Fatal("moving from the avatar into the upper dock closed it")
	}
	if got := groupGreenRuns(tt); len(got) != 2 {
		t.Fatalf("reopened group dock runs = %v, want two tools", got)
	}
	tt.MoveTo(ui.Point{X: 5, Y: 450})
	tt.Advance(16 * time.Millisecond)
	if !p.pageHover.Get() || p.toolsHover.Get() {
		t.Fatalf("leaving the group dock area: page=%v dock=%v", p.pageHover.Get(), p.toolsHover.Get())
	}
}
