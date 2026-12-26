package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	db "PushMe/internal/models"

	"github.com/egoist/mygo/ui"
)

func TestDetailStateUsesTheSettingsDirectory(t *testing.T) {
	dir := t.TempDir()
	got := detailStatePath(filepath.Join(dir, "setting.json"))
	want := filepath.Join(dir, "detail-state.json")
	if got != want {
		t.Fatalf("detail state path = %q, want %q", got, want)
	}
}

func TestDetailStateStoreRoundTripKeepsClosedAppearance(t *testing.T) {
	path := detailStatePath(filepath.Join(t.TempDir(), "setting.json"))
	store := newDetailStateStore(path)
	if _, ok := store.get(42); ok {
		t.Fatal("new store already has a record for message 42")
	}
	if got := defaultDataDetailState(); got != (dataDetailState{Radius: defaultWindowCornerRadius}) {
		t.Fatalf("default data detail state = %+v, want radius %d, normal layer, closed", got, defaultWindowCornerRadius)
	}

	store.set(42, dataDetailState{Open: true, Radius: 18, AlwaysOnTop: true}, true)
	store.set(7, dataDetailState{Open: true, Radius: 9}, true)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("open state was not written immediately: %v", err)
	}
	var envelope dataDetailStateFile
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("detail state is not valid JSON: %v", err)
	}
	if envelope.Version != detailStateVersion || len(envelope.DataDetails) != 2 {
		t.Fatalf("detail state envelope = %+v, want version %d with two records", envelope, detailStateVersion)
	}

	// A normal close only clears Open. The layout and pin are what a later
	// manual reopen should inherit.
	closed := dataDetailState{Open: false, Radius: 18, AlwaysOnTop: true}
	store.set(42, closed, true)
	reloaded := newDetailStateStore(path)
	got, ok := reloaded.get(42)
	if !ok || got != closed {
		t.Fatalf("closed record after reload = %+v, ok=%v; want %+v", got, ok, closed)
	}
	if got7, ok := reloaded.get(7); !ok || !got7.Open || got7.Radius != 9 || got7.AlwaysOnTop {
		t.Fatalf("second window record after reload = %+v, ok=%v", got7, ok)
	}
	if ids := reloaded.openIDs(); !reflect.DeepEqual(ids, []uint{7}) {
		t.Fatalf("startup restore IDs = %v, want only still-open message 7", ids)
	}
}

func TestDetailStateStoreDebouncesRadiusAndFlushesOnDemand(t *testing.T) {
	path := detailStatePath(filepath.Join(t.TempDir(), "setting.json"))
	store := newDetailStateStore(path)
	store.delay = time.Hour // keep the timer out of this test's way
	state := dataDetailState{Open: true, Radius: 13}
	store.set(5, state, false)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("debounced update wrote immediately: stat error = %v", err)
	}
	if err := store.flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	reloaded := newDetailStateStore(path)
	if got, ok := reloaded.get(5); !ok || got != state {
		t.Fatalf("record after flush = %+v, ok=%v; want %+v", got, ok, state)
	}
	if err := store.flush(); err != nil {
		t.Fatalf("second flush with no changes: %v", err)
	}
}

func TestDetailStateStoreToleratesBadFilesAndSanitizesRadius(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
	}{
		{"malformed", "{"},
		{"unsupported version", `{"version":2,"dataDetails":{"1":{"open":true,"radius":8}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := detailStatePath(filepath.Join(t.TempDir(), "setting.json"))
			if err := os.WriteFile(path, []byte(tc.data), 0o644); err != nil {
				t.Fatal(err)
			}
			store := newDetailStateStore(path)
			if _, ok := store.get(1); ok {
				t.Fatal("invalid state file was loaded")
			}
			state := dataDetailState{Open: true, Radius: 12}
			store.set(3, state, true)
			if got, ok := newDetailStateStore(path).get(3); !ok || got != state {
				t.Fatalf("state did not recover by writing a fresh file: got %+v ok=%v", got, ok)
			}
		})
	}

	path := detailStatePath(filepath.Join(t.TempDir(), "setting.json"))
	raw := []byte(`{"version":1,"dataDetails":{"9":{"open":true,"radius":-5},"abc":{"open":true},"0":{"open":true}}}`)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	store := newDetailStateStore(path)
	if got, ok := store.get(9); !ok || got.Radius != 0 {
		t.Fatalf("negative radius after load = %+v, ok=%v; want clamped to zero", got, ok)
	}
	if ids := store.openIDs(); !reflect.DeepEqual(ids, []uint{9}) {
		t.Fatalf("restore IDs from file with invalid keys = %v, want [9]", ids)
	}
}

func TestDataDetailOptionsCarryPerMessageGeometryKeyAndPin(t *testing.T) {
	state := dataDetailState{Open: true, Radius: 18, AlwaysOnTop: true}
	for _, kind := range []string{"data", "markdata", "chart", "echarts", "svg", "note"} {
		opts := messageWindowOptions(db.Msg{Type: kind})
		applyDataDetailOptions(&opts, 42, state)
		if opts.StateKey != "data-detail:42" || !opts.AlwaysOnTop {
			t.Errorf("%s options = StateKey %q, AlwaysOnTop %v; want per-message key and saved pin", kind, opts.StateKey, opts.AlwaysOnTop)
		}
	}
	first := messageWindowOptions(db.Msg{Type: "data"})
	second := messageWindowOptions(db.Msg{Type: "data"})
	applyDataDetailOptions(&first, 1, state)
	applyDataDetailOptions(&second, 2, state)
	if first.StateKey == second.StateKey {
		t.Fatalf("different data messages share geometry key %q", first.StateKey)
	}
	for _, kind := range []string{"text", "markdown", "url"} {
		opts := messageWindowOptions(db.Msg{Type: kind})
		if opts.StateKey != "" || opts.AlwaysOnTop {
			t.Errorf("ordinary %s detail unexpectedly got data detail state: %+v", kind, opts)
		}
	}
}

func TestMessagePageCloseSnapshotsPinAndKeepsLayout(t *testing.T) {
	path := detailStatePath(filepath.Join(t.TempDir(), "setting.json"))
	app := &App{detailStates: newDetailStateStore(path)}
	m := db.Msg{ID: 42, Type: "data", Content: "23.5°C"}
	p := &messagePage{
		app:     app,
		id:      42,
		msg:     ui.NewSignal(&m),
		pinned:  ui.NewSignal(false),
		corners: newWindowCornerResize(),
	}
	p.corners.fit(400, 400)
	if !p.corners.setRadius(18) {
		t.Fatal("test setup could not set radius 18")
	}
	p.setPinned(true)
	wantOpen := dataDetailState{Open: true, Radius: 18, AlwaysOnTop: true}
	if got, ok := app.detailStates.get(42); !ok || got != wantOpen {
		t.Fatalf("after pin toggle = %+v ok=%v, want %+v", got, ok, wantOpen)
	}

	// A close generated by app quit must leave the already-snapshotted open
	// state alone; the window is still open during OnBeforeQuit.
	app.quitting.Store(true)
	p.onClosed()
	if got, ok := app.detailStates.get(42); !ok || !got.Open {
		t.Fatalf("quit-generated close changed open state: %+v ok=%v", got, ok)
	}

	// A user close marks it closed but preserves position-independent looks.
	app.quitting.Store(false)
	p.onClosed()
	wantClosed := wantOpen
	wantClosed.Open = false
	if got, ok := app.detailStates.get(42); !ok || got != wantClosed {
		t.Fatalf("user close = %+v ok=%v, want %+v", got, ok, wantClosed)
	}
	if got, ok := newDetailStateStore(path).get(42); !ok || got != wantClosed {
		t.Fatalf("persisted user close = %+v ok=%v, want %+v", got, ok, wantClosed)
	}

	// If the row is gone or no longer a data message, its state is stale.
	text := db.Msg{ID: 42, Type: "text", Content: "plain"}
	p.msg.Set(&text)
	p.onClosed()
	if _, ok := app.detailStates.get(42); ok {
		t.Fatal("closing a non-data message kept a stale data detail record")
	}
}

func TestPageCloseCallbackMarksDataDetailClosed(t *testing.T) {
	path := detailStatePath(filepath.Join(t.TempDir(), "setting.json"))
	app := &App{
		detailStates: newDetailStateStore(path),
		windows:      make(map[string]childPage),
	}
	m := db.Msg{ID: 42, Type: "data", Content: "23.5°C"}
	p := &messagePage{
		app:     app,
		id:      42,
		msg:     ui.NewSignal(&m),
		pinned:  ui.NewSignal(false),
		corners: newWindowCornerResize(),
	}
	p.corners.fit(300, 300)
	app.detailStates.set(42, dataDetailState{Open: true, Radius: 8}, true)
	app.windows["message:42"] = p
	app.handlePageClosed("message:42", p)
	if got, ok := app.detailStates.get(42); !ok || got.Open {
		t.Fatalf("native close callback left record = %+v ok=%v, want retained closed record", got, ok)
	}
	if _, ok := app.windows["message:42"]; ok {
		t.Fatal("native close callback did not detach the page")
	}
}
