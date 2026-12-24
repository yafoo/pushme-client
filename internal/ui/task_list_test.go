package ui

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"PushMe/internal/core"
	db "PushMe/internal/models"
	"PushMe/internal/setting"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestSetMarkdownTaskOnlyChangesRequestedMarker(t *testing.T) {
	cases := []struct {
		name    string
		content string
		line    int
		checked bool
		want    string
		changed bool
	}{
		{"check", "- [ ] 买菜\n- [x] 写周报\n", 1, true, "- [x] 买菜\n- [x] 写周报\n", true},
		{"uncheck uppercase", "1. [X] 发布\n", 1, false, "1. [ ] 发布\n", true},
		{"nested", "  * [ ] 子任务\n", 1, true, "  * [x] 子任务\n", true},
		{"crlf keeps endings", "- [ ] 一\r\n- [x] 二\r\n", 2, false, "- [ ] 一\r\n- [ ] 二\r\n", true},
		{"cr keeps endings", "- [ ] 一\r- [ ] 二\r", 2, true, "- [ ] 一\r- [x] 二\r", true},
		{"already checked", "- [x] 已完成\n", 1, true, "- [x] 已完成\n", false},
		{"already unchecked uppercase", "- [X] 已完成\n", 1, true, "- [X] 已完成\n", false},
		{"line without task", "- 普通条目\n", 1, true, "- 普通条目\n", false},
		{"past end", "- [ ] 唯一一行", 3, true, "- [ ] 唯一一行", false},
		{"zero line", "- [ ] 唯一一行", 0, true, "- [ ] 唯一一行", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := setMarkdownTask(tc.content, tc.line, tc.checked)
			if got != tc.want || changed != tc.changed {
				t.Fatalf("setMarkdownTask(%q, %d, %v) = %q, %v; want %q, %v",
					tc.content, tc.line, tc.checked, got, changed, tc.want, tc.changed)
			}
		})
	}
}

func newUIEventTestApp(t *testing.T) (*App, *core.Core) {
	t.Helper()
	if err := db.InitDb(filepath.Join(t.TempDir(), "data.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.Db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store, err := setting.NewStore(filepath.Join(t.TempDir(), "setting.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Api.Enable = false
	cfg.Host.Enable = false
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return &App{core: c, windows: make(map[string]childPage)}, c
}

func nextMessageEvent(t *testing.T, events <-chan core.Event) core.Event {
	t.Helper()
	select {
	case ev := <-events:
		if ev.Kind != core.EventMessage {
			t.Fatalf("event kind = %q, want %q", ev.Kind, core.EventMessage)
		}
		return ev
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the core message event")
		return core.Event{}
	}
}

func TestNoteTaskCheckboxesPersistAndRefreshOpenViews(t *testing.T) {
	a, c := newUIEventTestApp(t)
	const initial = "- [ ] 买菜\n- [x] 写周报\n"
	note, err := c.AddNote("今日待办", initial, "2026-12-24 18:40:00")
	if err != nil {
		t.Fatal(err)
	}
	detail := &messagePage{
		app:        a,
		id:         note.ID,
		msg:        ui.NewSignal(&note),
		rich:       ui.NewSignal[*mygo.WebView](nil),
		confirm:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	detailUI := ui.NewTester(detail.view, 316, 539)
	dashboard := &dashboardPage{
		app:       a,
		messages:  ui.NewSignalFunc([]db.Msg(nil), slices.Equal),
		web:       make(map[uint]*mygo.WebView),
		pageHover: ui.NewSignal(false),
		width:     ui.NewSignal(316),
	}
	dashboard.refresh()
	dashboardUI := ui.NewTester(dashboard.view, 316, 539)
	a.windows[detail.pageKey()] = detail
	a.windows[dashboard.pageKey()] = dashboard

	if detailUI.Checked("买菜") || detailUI.Checked("写周报") != true ||
		dashboardUI.Checked("买菜") || dashboardUI.Checked("写周报") != true {
		t.Fatal("initial task states were not rendered from the note source")
	}
	events, unsubscribe := c.Subscribe(8)
	defer unsubscribe()

	// Checking in the detail view saves the marker, and the core event
	// refreshes both the detail and the open dashboard note.
	if err := detailUI.Click("买菜"); err != nil {
		t.Fatal(err)
	}
	const checked = "- [x] 买菜\n- [x] 写周报\n"
	if got := c.GetMessage(note.ID).Content; got != checked {
		t.Fatalf("stored note after checking = %q, want %q", got, checked)
	}
	ev := nextMessageEvent(t, events)
	if ev.Message.ID != note.ID || ev.Message.Type != "note" {
		t.Fatalf("event message = #%d %q, want note #%d", ev.Message.ID, ev.Message.Type, note.ID)
	}
	a.handleEvent(ev)
	detailUI.Frame()
	dashboardUI.Frame()
	if !detailUI.Checked("买菜") || !dashboardUI.Checked("买菜") {
		t.Fatalf("the checked task was not refreshed in both open views: detail=%q dashboard=%q stored=%q list=%+v",
			detailUI.Texts(), dashboardUI.Texts(), c.GetMessage(note.ID).Content, dashboard.messages.Peek())
	}
	if !detailUI.Checked("写周报") || !dashboardUI.Checked("写周报") {
		t.Fatal("another task changed when only the clicked line was updated")
	}

	// A checkbox in the dashboard must handle the click itself instead of
	// opening the detail window. Its change also refreshes the open detail.
	if err := dashboardUI.Click("买菜"); err != nil {
		t.Fatal(err)
	}
	if got := c.GetMessage(note.ID).Content; got != initial {
		t.Fatalf("stored note after unchecking = %q, want %q", got, initial)
	}
	ev = nextMessageEvent(t, events)
	a.handleEvent(ev)
	detailUI.Frame()
	dashboardUI.Frame()
	if detailUI.Checked("买菜") || dashboardUI.Checked("买菜") {
		t.Fatal("the unchecked task was not refreshed in both open views")
	}
	if !detailUI.Checked("写周报") || !dashboardUI.Checked("写周报") {
		t.Fatal("the other task should remain checked")
	}
	if len(a.windows) != 2 {
		t.Fatalf("clicking a task opened or closed child windows: %v", a.windows)
	}
}

func TestOpenDataViewsFollowCoreUpdates(t *testing.T) {
	a, c := newUIEventTestApp(t)
	dashboard := &dashboardPage{
		app:       a,
		messages:  ui.NewSignalFunc([]db.Msg(nil), slices.Equal),
		web:       make(map[uint]*mygo.WebView),
		pageHover: ui.NewSignal(false),
		width:     ui.NewSignal(316),
	}
	dashboard.refresh()
	dashboardUI := ui.NewTester(dashboard.view, 316, 539)
	a.windows[dashboard.pageKey()] = dashboard
	events, unsubscribe := c.Subscribe(8)
	defer unsubscribe()

	ctx := context.Background()
	cpu, err := c.Process(ctx, db.Msg{Title: "CPU", Content: "CPU 21%", Type: "data"})
	if err != nil {
		t.Fatal(err)
	}
	ev := nextMessageEvent(t, events)
	a.handleEvent(ev)
	dashboardUI.Frame()
	if !dashboardUI.HasExactText("CPU 21%") {
		t.Fatalf("new data message did not appear on the open dashboard: texts=%q stored=%+v data=%+v list=%+v event=%+v",
			dashboardUI.Texts(), c.GetMessage(cpu.ID), c.DataList(), dashboard.messages.Peek(), ev)
	}

	detail := &messagePage{
		app:        a,
		id:         cpu.ID,
		msg:        ui.NewSignal(&cpu),
		rich:       ui.NewSignal[*mygo.WebView](nil),
		confirm:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	detailUI := ui.NewTester(detail.view, 316, 539)
	a.windows[detail.pageKey()] = detail
	if !detailUI.HasExactText("CPU 21%") {
		t.Fatalf("detail did not initially show the data message: %q", detailUI.Texts())
	}

	// A later data message with the same title updates the existing row.
	if _, err := c.Process(ctx, db.Msg{Title: "CPU", Content: "CPU 26%", Type: "data"}); err != nil {
		t.Fatal(err)
	}
	ev = nextMessageEvent(t, events)
	if ev.Message.ID != cpu.ID {
		t.Fatalf("update event id = %d, want existing message %d", ev.Message.ID, cpu.ID)
	}
	a.handleEvent(ev)
	dashboardUI.Frame()
	detailUI.Frame()
	if !dashboardUI.HasExactText("CPU 26%") || dashboardUI.HasExactText("CPU 21%") {
		t.Fatalf("open dashboard did not replace the updated value: %q", dashboardUI.Texts())
	}
	if !detailUI.HasExactText("CPU 26%") || detailUI.HasExactText("CPU 21%") {
		t.Fatalf("open detail did not replace the updated value: %q", detailUI.Texts())
	}
	list := dashboard.messages.Peek()
	if len(list) != 1 || list[0].ID != cpu.ID || list[0].Content != "CPU 26%" {
		t.Fatalf("dashboard data after update = %+v", list)
	}

	// A new data card is added while the first detail stays open.
	mem, err := c.Process(ctx, db.Msg{Title: "内存", Content: "内存 60%", Type: "data"})
	if err != nil {
		t.Fatal(err)
	}
	ev = nextMessageEvent(t, events)
	a.handleEvent(ev)
	dashboardUI.Frame()
	detailUI.Frame()
	if !dashboardUI.HasExactText("内存 60%") {
		t.Fatalf("second data message did not appear on the open dashboard: %q", dashboardUI.Texts())
	}
	if list := dashboard.messages.Peek(); len(list) != 2 {
		t.Fatalf("dashboard data after adding a second message = %+v", list)
	}
	if got := detail.msg.Peek(); got == nil || got.ID != cpu.ID || got.Content != "CPU 26%" {
		t.Fatalf("another message's event changed the open CPU detail: %+v", got)
	}
	_ = mem
}
