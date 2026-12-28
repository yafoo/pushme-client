package ui

import (
	"image"
	"image/color"
	"math"
	"testing"

	db "PushMe/internal/models"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const dashboardMarkdownFixture = "# 今日待办\n\n- [ ] 买菜做饭\n- [x] 写周报\n\n普通段落，第二行。\n\n## 小标题\n\n1. 第一项\n2. 第二项\n\n> 引用一段文字\n\n| 名称 | 数值 |\n| --- | --- |\n| CPU | 23% |\n"

func mustAccess(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	a, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing accessibility element role=%v name=%q", role, name)
	}
	return a
}

func TestDashboardMarkdownIsMoreCompactThanDetail(t *testing.T) {
	baseline := ui.NewTester(func() {
		markdown.View(dashboardMarkdownFixture, &detailMarkdown)
	}, 141.5, 600)
	baseline.Frame()
	baseParagraph := mustAccess(t, baseline, ui.RoleText, "普通段落，第二行。")
	baseTask := mustAccess(t, baseline, ui.RoleCheckBox, "买菜做饭")
	baseNextTask := mustAccess(t, baseline, ui.RoleCheckBox, "写周报")

	a, _ := newUIEventTestApp(t)
	for _, typ := range []string{"markdata", "note"} {
		t.Run(typ, func(t *testing.T) {
			page := &dashboardPage{app: a}
			m := db.Msg{Title: "今日待办", Date: "2026-12-24 18:40:00", Type: typ, Content: dashboardMarkdownFixture}
			compact := ui.NewTester(func() { page.card(m) }, 141.5, 600)
			compact.Frame()

			paragraph := mustAccess(t, compact, ui.RoleText, "普通段落，第二行。")
			if paragraph.Bounds.H >= baseParagraph.Bounds.H {
				t.Fatalf("card body height = %.2f, want less than the detail height %.2f", paragraph.Bounds.H, baseParagraph.Bounds.H)
			}
			heading := mustAccess(t, compact, ui.RoleHeading, "小标题")
			baseHeading := mustAccess(t, baseline, ui.RoleHeading, "小标题")
			if heading.Bounds.H >= baseHeading.Bounds.H {
				t.Fatalf("card heading height = %.2f, want less than the detail height %.2f", heading.Bounds.H, baseHeading.Bounds.H)
			}

			task := mustAccess(t, compact, ui.RoleCheckBox, "买菜做饭")
			nextTask := mustAccess(t, compact, ui.RoleCheckBox, "写周报")
			if pitch := nextTask.Bounds.Y - task.Bounds.Y; pitch >= baseNextTask.Bounds.Y-baseTask.Bounds.Y {
				t.Fatalf("task pitch = %.2f, want less than the detail pitch %.2f", pitch, baseNextTask.Bounds.Y-baseTask.Bounds.Y)
			}
		})
	}
}

func TestDashboardNoteTasksHaveTightGapAndAlignedInk(t *testing.T) {
	a, _ := newUIEventTestApp(t)
	page := &dashboardPage{app: a}
	m := db.Msg{Title: "今日待办", Date: "2026-12-24 18:40:00", Type: "note", Content: dashboardMarkdownFixture}
	compact := ui.NewTester(func() { page.card(m) }, 141.5, 600)
	compact.Frame()
	baseline := ui.NewTester(func() {
		markdown.View(dashboardMarkdownFixture, &noteMarkdown)
	}, 141.5, 600)
	baseline.Frame()

	// The note card uses the standard note-paper yellow #FFF2A6. Measure the rows containing actual glyph and
	// checkbox ink, rather than only the taller line boxes in the access tree.
	background := color.RGBA{R: 0xFF, G: 0xF2, B: 0xA6, A: 255}
	image := compact.Image()
	for _, label := range []string{"买菜做饭", "写周报"} {
		t.Run(label, func(t *testing.T) {
			box := mustAccess(t, compact, ui.RoleCheckBox, label)
			text := mustAccess(t, compact, ui.RoleText, label)
			baseBox := mustAccess(t, baseline, ui.RoleCheckBox, label)
			baseText := mustAccess(t, baseline, ui.RoleText, label)

			gap := text.Bounds.X - (box.Bounds.X + box.Bounds.W)
			baseGap := baseText.Bounds.X - (baseBox.Bounds.X + baseBox.Bounds.W)
			if gap < 3 || gap > baseGap-3 {
				t.Fatalf("checkbox-to-text gap = %.2f DIP, want a readable gap at least 3 DIP smaller than the detail gap %.2f", gap, baseGap)
			}
			boxCenter := inkRowCenter(t, image, box.Bounds, background)
			textCenter := inkRowCenter(t, image, text.Bounds, background)
			if difference := math.Abs(boxCenter - textCenter); difference > 1.5 {
				t.Fatalf("checkbox ink center row = %.1f, text ink center row = %.1f; difference %.1f px exceeds 1.5 px", boxCenter, textCenter, difference)
			}
		})
	}
}

// inkRowCenter returns the midpoint of the rows in bounds that contain
// pixels visibly different from the background.
func inkRowCenter(t *testing.T, img *image.RGBA, bounds ui.Rect, background color.RGBA) float64 {
	t.Helper()
	x0 := max(img.Rect.Min.X, int(math.Floor(float64(bounds.X))))
	x1 := min(img.Rect.Max.X-1, int(math.Ceil(float64(bounds.X+bounds.W)))-1)
	y0 := max(img.Rect.Min.Y, int(math.Floor(float64(bounds.Y))))
	y1 := min(img.Rect.Max.Y-1, int(math.Ceil(float64(bounds.Y+bounds.H)))-1)
	top, bottom := -1, -1
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			pixel := img.RGBAAt(x, y)
			if absChannelDiff(pixel.R, background.R) > 10 ||
				absChannelDiff(pixel.G, background.G) > 10 ||
				absChannelDiff(pixel.B, background.B) > 10 {
				if top == -1 {
					top = y
				}
				bottom = y
				break
			}
		}
	}
	if top == -1 {
		t.Fatalf("no ink found inside bounds %+v", bounds)
	}
	return float64(top+bottom) / 2
}

func absChannelDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
