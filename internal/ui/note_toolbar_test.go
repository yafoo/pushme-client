package ui

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func noteRuneLen(text string) int {
	return len([]rune(text))
}

func TestNoteMarkdownHeadingCycle(t *testing.T) {
	text, start, end := "Title", 2, 2
	for level := 1; level <= 6; level++ {
		want := strings.Repeat("#", level) + " Title"
		text, start, end = applyNoteMarkdown(text, start, end, noteMarkdownHeading)
		wantCaret := noteRuneLen(want)
		if text != want || start != wantCaret || end != wantCaret {
			t.Fatalf("heading level %d = %q [%d,%d], want %q [%d,%d]", level, text, start, end, want, wantCaret, wantCaret)
		}
	}
	text, start, end = applyNoteMarkdown(text, start, end, noteMarkdownHeading)
	if text != "Title" || start != 5 || end != 5 {
		t.Fatalf("heading after level 6 = %q [%d,%d], want plain Title with caret at 5", text, start, end)
	}

	text, start, end = applyNoteMarkdown("###   Title", 0, 0, noteMarkdownHeading)
	if want := "#### Title"; text != want || start != noteRuneLen(want) || end != start {
		t.Fatalf("heading with extra spaces = %q [%d,%d], want %q at line end", text, start, end, want)
	}

	text, start, end = applyNoteMarkdown("first\n### second\nlast", noteRuneLen("first\n### sec"), noteRuneLen("first\n### sec"), noteMarkdownHeading)
	want := "first\n#### second\nlast"
	wantCaret := noteRuneLen("first\n#### second")
	if text != want || start != wantCaret || end != wantCaret {
		t.Fatalf("heading on middle line = %q [%d,%d], want %q [%d,%d]", text, start, end, want, wantCaret, wantCaret)
	}

	text, start, end = applyNoteMarkdown("", 0, 0, noteMarkdownHeading)
	if text != "# " || start != 2 || end != 2 {
		t.Fatalf("empty heading = %q [%d,%d], want %q with caret after the space", text, start, end, "# ")
	}

	text, start, end = applyNoteMarkdown("######   foo", 0, 0, noteMarkdownHeading)
	if text != "foo" || start != 3 || end != 3 {
		t.Fatalf("heading after level 6 with spaces = %q [%d,%d], want plain foo at caret 3", text, start, end)
	}
}

func TestNoteMarkdownInlineWrappers(t *testing.T) {
	tests := []struct {
		name          string
		command       noteMarkdownCommand
		input         string
		start, end    int
		want          string
		wantStart     int
		wantEnd       int
		toggleBack    bool
		wantPlain     string
		wantPlainFrom int
		wantPlainTo   int
	}{
		{
			name: "bold inserts and selects placeholder", command: noteMarkdownBold,
			input: "你好", start: 1, end: 1,
			want: "你**文本**好", wantStart: 3, wantEnd: 5,
			toggleBack: true, wantPlain: "你文本好", wantPlainFrom: 1, wantPlainTo: 3,
		},
		{
			name: "bold wraps selection and unwraps it", command: noteMarkdownBold,
			input: "hello", start: 0, end: 5,
			want: "**hello**", wantStart: 2, wantEnd: 7,
			toggleBack: true, wantPlain: "hello", wantPlainFrom: 0, wantPlainTo: 5,
		},
		{
			name: "italic removes one star of bold", command: noteMarkdownItalic,
			input: "**word**", start: 2, end: 6,
			want: "*word*", wantStart: 1, wantEnd: 5,
			toggleBack: true, wantPlain: "word", wantPlainFrom: 0, wantPlainTo: 4,
		},
		{
			name: "italic wraps selected unicode text", command: noteMarkdownItalic,
			input: "😀你好", start: 1, end: 3,
			want: "😀*你好*", wantStart: 2, wantEnd: 4,
			toggleBack: true, wantPlain: "😀你好", wantPlainFrom: 1, wantPlainTo: 3,
		},
		{
			name: "strikethrough inserts placeholder", command: noteMarkdownStrikethrough,
			input: "x", start: 1, end: 1,
			want: "x~~文本~~", wantStart: 3, wantEnd: 5,
			toggleBack: true, wantPlain: "x文本", wantPlainFrom: 1, wantPlainTo: 3,
		},
		{
			name: "strikethrough wraps and unwraps", command: noteMarkdownStrikethrough,
			input: "abc", start: 0, end: 3,
			want: "~~abc~~", wantStart: 2, wantEnd: 5,
			toggleBack: true, wantPlain: "abc", wantPlainFrom: 0, wantPlainTo: 3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, start, end := applyNoteMarkdown(tc.input, tc.start, tc.end, tc.command)
			if got != tc.want || start != tc.wantStart || end != tc.wantEnd {
				t.Fatalf("apply = %q [%d,%d], want %q [%d,%d]", got, start, end, tc.want, tc.wantStart, tc.wantEnd)
			}
			if tc.toggleBack {
				got, start, end = applyNoteMarkdown(got, start, end, tc.command)
				if got != tc.wantPlain || start != tc.wantPlainFrom || end != tc.wantPlainTo {
					t.Fatalf("second apply = %q [%d,%d], want %q [%d,%d]", got, start, end, tc.wantPlain, tc.wantPlainFrom, tc.wantPlainTo)
				}
			}
		})
	}
}

func TestNoteMarkdownLink(t *testing.T) {
	got, start, end := applyNoteMarkdown("ab", 1, 1, noteMarkdownLink)
	if want := "a[链接文本](URL)b"; got != want || start != 8 || end != 11 {
		t.Fatalf("empty link = %q [%d,%d], want %q selecting URL [8,11]", got, start, end, want)
	}
	if got, _, _ := applyNoteMarkdown("see docs!", 4, 8, noteMarkdownLink); got != "see [docs](URL)!" {
		t.Fatalf("selected link = %q, want URL placeholder after the selected text", got)
	}
	got, start, end = applyNoteMarkdown("see docs!", 4, 8, noteMarkdownLink)
	if start != 11 || end != 14 || string([]rune(got)[start:end]) != "URL" {
		t.Fatalf("selected link selection = %d..%d of %q, want the URL placeholder", start, end, got)
	}
	got, start, end = applyNoteMarkdown("a(b)", 0, 3, noteMarkdownLink)
	if start != 6 || end != 9 || string([]rune(got)[start:end]) != "URL" {
		t.Fatalf("link containing a parenthesis = %q [%d,%d], want the trailing URL selected", got, start, end)
	}
}

func TestNoteMarkdownCode(t *testing.T) {
	got, start, end := applyNoteMarkdown("ab", 1, 1, noteMarkdownCode)
	if want := "a`代码`b"; got != want || start != 2 || end != 4 {
		t.Fatalf("empty inline code = %q [%d,%d], want %q [2,4]", got, start, end, want)
	}

	input := "x code y"
	got, start, end = applyNoteMarkdown(input, 2, 6, noteMarkdownCode)
	if want := "x `code` y"; got != want || start != 3 || end != 7 {
		t.Fatalf("inline code = %q [%d,%d], want %q [3,7]", got, start, end, want)
	}
	got, start, end = applyNoteMarkdown(got, start, end, noteMarkdownCode)
	if want := "x ```\ncode\n``` y"; got != want || start != 6 || end != 10 {
		t.Fatalf("fenced code = %q [%d,%d], want %q [6,10]", got, start, end, want)
	}
	got, start, end = applyNoteMarkdown(got, start, end, noteMarkdownCode)
	if got != input || start != 2 || end != 6 {
		t.Fatalf("code toggled back = %q [%d,%d], want %q [2,6]", got, start, end, input)
	}
}

func TestNoteMarkdownQuote(t *testing.T) {
	got, start, end := applyNoteMarkdown("hello", 2, 2, noteMarkdownQuote)
	if want := "> hello"; got != want || start != noteRuneLen(want) || end != start {
		t.Fatalf("add quote = %q [%d,%d], want %q at line end", got, start, end, want)
	}
	got, start, end = applyNoteMarkdown(got, start, end, noteMarkdownQuote)
	if got != "hello" || start != 5 || end != 5 {
		t.Fatalf("remove quote = %q [%d,%d], want hello [5,5]", got, start, end)
	}
	if got, _, _ := applyNoteMarkdown(">quoted", 0, 0, noteMarkdownQuote); got != "quoted" {
		t.Fatalf("quote without space = %q, want quoted", got)
	}
	got, start, end = applyNoteMarkdown("a\nb\nc", 2, 2, noteMarkdownQuote)
	want := "a\n> b\nc"
	wantCaret := noteRuneLen("a\n> b")
	if got != want || start != wantCaret || end != wantCaret {
		t.Fatalf("middle line quote = %q [%d,%d], want %q [%d,%d]", got, start, end, want, wantCaret, wantCaret)
	}
}

func TestNoteMarkdownListCycle(t *testing.T) {
	text, start, end := "task", 4, 4
	steps := []struct {
		want      string
		wantCaret int
	}{
		{"- task", 2},
		{"1. task", 3},
		{"- [ ] task", 6},
		{"task", 0},
	}
	for i, step := range steps {
		text, start, end = applyNoteMarkdown(text, start, end, noteMarkdownList)
		if text != step.want || start != step.wantCaret || end != step.wantCaret {
			t.Fatalf("list step %d = %q [%d,%d], want %q [%d,%d]", i+1, text, start, end, step.want, step.wantCaret, step.wantCaret)
		}
	}

	text, start, end = "", 0, 0
	emptySteps := []struct {
		want      string
		wantCaret int
	}{
		{"- ", 2},
		{"1. ", 3},
		{"- [ ] ", 6},
		{"", 0},
	}
	for i, step := range emptySteps {
		text, start, end = applyNoteMarkdown(text, start, end, noteMarkdownList)
		if text != step.want || start != step.wantCaret || end != step.wantCaret {
			t.Fatalf("empty list step %d = %q [%d,%d], want %q [%d,%d]", i+1, text, start, end, step.want, step.wantCaret, step.wantCaret)
		}
	}
}

func TestNoteMarkdownListBoundaries(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		cursor    int
		want      string
		wantCaret int
	}{
		{"unchecked empty box", "- [ ]", 0, "", 0},
		{"unchecked box without separating space", "- [ ]x", 0, "", 0},
		{"ordered with tab", "12.\tfoo", 4, "- [ ] foo", 6},
		{"ordered needs a space or end", "1.foo", 0, "- 1.foo", 2},
		{"unicode item", "- 😀", 3, "1. 😀", 3},
		{"middle line keeps neighbours", "a\n- b\nc", 3, "a\n1. b\nc", 5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, start, end := applyNoteMarkdown(tc.input, tc.cursor, tc.cursor, noteMarkdownList)
			if got != tc.want || start != tc.wantCaret || end != tc.wantCaret {
				t.Fatalf("apply = %q [%d,%d], want %q [%d,%d]", got, start, end, tc.want, tc.wantCaret, tc.wantCaret)
			}
		})
	}
}

func TestNoteMarkdownSelectionIsNormalised(t *testing.T) {
	got, start, end := applyNoteMarkdown("你好", 99, -3, noteMarkdownHeading)
	if got != "# 你好" || start != 4 || end != 4 {
		t.Fatalf("out-of-range selection = %q [%d,%d], want both characters selected and wrapped as %q", got, start, end, "# 你好")
	}
	got, start, end = applyNoteMarkdown("abc", 3, 0, noteMarkdownCommand(255))
	if got != "abc" || start != 0 || end != 3 {
		t.Fatalf("unknown command = %q [%d,%d], want unchanged text with ordered selection [0,3]", got, start, end)
	}
}

func newNoteToolbarTester(t *testing.T, content string) (*noteEditorPage, *ui.Tester) {
	t.Helper()
	p := &noteEditorPage{
		title: ui.NewSignal(""), content: ui.NewSignal(content), notice: ui.NewSignal(""), confirm: ui.NewSignal(false),
	}
	tt := ui.NewTester(p.view, defaultWindowWidth, defaultWindowHeight)
	tt.Frame()
	return p, tt
}

func noteToolButton(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("toolbar button %q is missing from the accessibility tree", label)
	}
	return info
}

func clickNoteToolButton(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	info := noteToolButton(t, tt, label)
	if info.Description != label {
		t.Fatalf("toolbar button %q tooltip = %q, want the same label", label, info.Description)
	}
	b := info.Bounds
	tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
}

func TestNoteToolbarLayout(t *testing.T) {
	_, tt := newNoteToolbarTester(t, "")
	if len(noteMarkdownTools) != 8 || len(noteToolbarIcons) != 8 {
		t.Fatalf("toolbar has %d tools and %d icons, want 8 of each", len(noteMarkdownTools), len(noteToolbarIcons))
	}

	tests := []struct {
		width     float32
		buttonW   float32
		wantNames []string
	}{
		{defaultWindowWidth, 33.75, []string{"标题", "加粗", "斜体", "删除线", "链接", "代码", "引用", "列表"}},
		{500, 40, []string{"标题", "加粗", "斜体", "删除线", "链接", "代码", "引用", "列表"}},
		{280, 31.25, []string{"标题", "加粗", "斜体", "删除线", "链接", "代码", "引用", "列表"}},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("width_%.0f", tc.width), func(t *testing.T) {
			tt.Resize(tc.width, defaultWindowHeight)
			tt.Frame()
			var prev ui.Rect
			for i, name := range tc.wantNames {
				b := noteToolButton(t, tt, name).Bounds
				if math.Abs(float64(b.W-tc.buttonW)) > 0.02 || math.Abs(float64(b.H-noteToolbarButtonSize)) > 0.02 {
					t.Errorf("width %.2f: %s bounds = %+v, want %.2f x %d", tc.width, name, b, tc.buttonW, noteToolbarButtonSize)
				}
				if i == 0 {
					title, ok := tt.Find("标题")
					if !ok {
						t.Fatalf("width %.2f: title field not found", tc.width)
					}
					if b.Y != title.Y+title.H {
						t.Errorf("width %.2f: toolbar starts at y=%v, want it flush against the title field bottom at y=%v", tc.width, b.Y, title.Y+title.H)
					}
					content, ok := tt.Find("内容")
					if !ok {
						t.Fatalf("width %.2f: content field not found", tc.width)
					}
					if content.Y != b.Y+b.H {
						t.Errorf("width %.2f: content starts at y=%v, want it flush against the toolbar bottom at y=%v", tc.width, content.Y, b.Y+b.H)
					}
					if math.Abs(float64(b.X-8)) > 0.02 || math.Abs(float64(b.Y-42)) > 0.02 {
						t.Errorf("width %.2f: first button at (%v,%v), want (8,42)", tc.width, b.X, b.Y)
					}
				} else if math.Abs(float64(b.X-(prev.X+prev.W+noteToolbarGap))) > 0.02 || b.Y != prev.Y {
					t.Errorf("width %.2f: %s at x=%v y=%v, want x=%v y=%v after %s", tc.width, name, b.X, b.Y, prev.X+prev.W+noteToolbarGap, prev.Y, tc.wantNames[i-1])
				}
				prev = b
			}
		})
	}
}

func TestNoteToolbarEditsSelectionAndKeepsFocus(t *testing.T) {
	tests := []struct {
		label            string
		input            string
		start, end       int
		want             string
		wantFrom, wantTo int
	}{
		{"标题", "标题", 0, 0, "# 标题", 4, 4},
		{"加粗", "hello world", 6, 11, "hello **world**", 8, 13},
		{"斜体", "hello world", 0, 5, "*hello* world", 1, 6},
		{"删除线", "hello world", 6, 11, "hello ~~world~~", 8, 13},
		{"链接", "hello world", 6, 11, "hello [world](URL)", 14, 17},
		{"代码", "hello world", 6, 11, "hello `world`", 7, 12},
		{"引用", "hello world", 5, 5, "> hello world", 13, 13},
		{"列表", "hello world", 0, 0, "- hello world", 2, 2},
	}
	for _, tc := range tests {
		t.Run(tc.label, func(t *testing.T) {
			p, tt := newNoteToolbarTester(t, tc.input)
			if err := tt.Focus("内容"); err != nil {
				t.Fatalf("focus editor: %v", err)
			}
			p.editor.SetTextSelection(tc.start, tc.end)
			tt.Frame()
			clickNoteToolButton(t, tt, tc.label)
			if got := p.content.Peek(); got != tc.want {
				t.Fatalf("content after %s = %q, want %q", tc.label, got, tc.want)
			}
			start, end := p.editor.TextSelection()
			if start != tc.wantFrom || end != tc.wantTo {
				t.Fatalf("selection after %s = [%d,%d], want [%d,%d]", tc.label, start, end, tc.wantFrom, tc.wantTo)
			}
			if !tt.Focused("内容") {
				t.Fatalf("focus left the editor after clicking %s", tc.label)
			}
		})
	}
}

func TestNoteToolbarClickAgainTogglesAndCanTypeOverPlaceholder(t *testing.T) {
	p, tt := newNoteToolbarTester(t, "hello world")
	if err := tt.Focus("内容"); err != nil {
		t.Fatalf("focus editor: %v", err)
	}
	p.editor.SetTextSelection(6, 11)
	tt.Frame()
	clickNoteToolButton(t, tt, "加粗")
	if got := p.content.Peek(); got != "hello **world**" {
		t.Fatalf("content after bold = %q", got)
	}
	clickNoteToolButton(t, tt, "加粗")
	if got := p.content.Peek(); got != "hello world" {
		t.Fatalf("content after second bold click = %q, want the original text", got)
	}
	if start, end := p.editor.TextSelection(); start != 6 || end != 11 {
		t.Fatalf("selection after toggling bold off = [%d,%d], want the original word [6,11]", start, end)
	}

	p.editor.SetTextSelection(5, 5)
	tt.Frame()
	clickNoteToolButton(t, tt, "斜体")
	if got := p.content.Peek(); got != "hello*文本* world" {
		t.Fatalf("content after inserting italic placeholder = %q", got)
	}
	if start, end := p.editor.TextSelection(); start != 6 || end != 8 {
		t.Fatalf("selection after inserting italic placeholder = [%d,%d], want placeholder [6,8]", start, end)
	}
	if !tt.Focused("内容") {
		t.Fatal("focus left the editor after clicking the italic button")
	}
	tt.Type("强调")
	if got := p.content.Peek(); got != "hello*强调* world" {
		t.Fatalf("typing after toolbar click = %q, want it to replace the selected placeholder", got)
	}
}

func TestNoteToolbarEditIsOneUndoStep(t *testing.T) {
	p, tt := newNoteToolbarTester(t, "hello world")
	if err := tt.Focus("内容"); err != nil {
		t.Fatalf("focus editor: %v", err)
	}
	p.editor.SetTextSelection(6, 11)
	tt.Frame()
	clickNoteToolButton(t, tt, "加粗")
	if got := p.content.Peek(); got != "hello **world**" {
		t.Fatalf("content after bold = %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := p.content.Peek(); got != "hello world" {
		t.Fatalf("content after undo = %q, want the original text restored in one step", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if got := p.content.Peek(); got != "hello **world**" {
		t.Fatalf("content after redo = %q, want the toolbar edit restored", got)
	}
}
