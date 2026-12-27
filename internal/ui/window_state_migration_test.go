package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestLegacyWindowStateMigrationKeepsVisibleBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), mygoWindowStateFileName)
	legacy := map[string]mygo.WindowState{
		"data-detail:29590": {
			X: 1681, Y: 171, Width: 209, Height: 201,
			PixelX: 1681, PixelY: 171, PixelWidth: 209, PixelHeight: 201,
		},
		"main": {
			X: 1180, Y: 234, Width: 420, Height: 680,
			PixelX: 1180, PixelY: 234, PixelWidth: 420, PixelHeight: 680,
		},
	}
	writeWindowStateFile(t, path, legacy)

	if err := migrateLegacyWindowStateFile(path); err != nil {
		t.Fatalf("migrate legacy window state: %v", err)
	}
	got := readWindowStateFile(t, path)
	wantCompact := mygo.WindowState{
		X: 1689, Y: 171, Width: 193, Height: 193,
		PixelX: 1689, PixelY: 171, PixelWidth: 193, PixelHeight: 193,
	}
	if got["data-detail:29590"] != wantCompact {
		t.Errorf("migrated compact bounds = %+v, want %+v", got["data-detail:29590"], wantCompact)
	}
	wantMain := mygo.WindowState{
		X: 1188, Y: 234, Width: 404, Height: 672,
		PixelX: 1188, PixelY: 234, PixelWidth: 404, PixelHeight: 672,
	}
	if got["main"] != wantMain {
		t.Errorf("migrated main bounds = %+v, want %+v", got["main"], wantMain)
	}
	if _, ok := got[legacyFrameMigratedKey]; !ok {
		t.Fatal("migration marker was not saved")
	}

	// MyGo saves the marker with its ordinary states. A later launch must not
	// subtract the old frame again.
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyWindowStateFile(path); err != nil {
		t.Fatalf("second migration: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("migration ran twice:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestLegacyWindowStateMigrationScalesPixelInsets(t *testing.T) {
	path := filepath.Join(t.TempDir(), mygoWindowStateFileName)
	writeWindowStateFile(t, path, map[string]mygo.WindowState{
		"data-detail:1": {
			X: 100, Y: 100, Width: 316, Height: 308,
			PixelX: 150, PixelY: 150, PixelWidth: 474, PixelHeight: 462,
		},
	})
	if err := migrateLegacyWindowStateFile(path); err != nil {
		t.Fatalf("migrate scaled window state: %v", err)
	}
	got := readWindowStateFile(t, path)["data-detail:1"]
	want := mygo.WindowState{
		X: 108, Y: 100, Width: 300, Height: 300,
		PixelX: 162, PixelY: 150, PixelWidth: 450, PixelHeight: 450,
	}
	if got != want {
		t.Fatalf("migrated scaled bounds = %+v, want %+v", got, want)
	}
}

func TestLegacyWindowStateMigrationLeavesMissingEmptyAndDamagedFiles(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.json")
	if err := migrateLegacyWindowStateFile(missing); err != nil {
		t.Fatalf("missing state file: %v", err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing state file was created: %v", err)
	}

	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyWindowStateFile(empty); err != nil {
		t.Fatalf("empty state file: %v", err)
	}
	if got := readWindowStateFile(t, empty); len(got) != 0 {
		t.Fatalf("empty state file gained entries: %v", got)
	}

	damaged := filepath.Join(dir, "damaged.json")
	const damagedText = "{not-json"
	if err := os.WriteFile(damaged, []byte(damagedText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyWindowStateFile(damaged); err == nil {
		t.Fatal("damaged state file was accepted")
	}
	if raw, err := os.ReadFile(damaged); err != nil || string(raw) != damagedText {
		t.Fatalf("damaged state file was changed: %q, %v", raw, err)
	}
}

func writeWindowStateFile(t *testing.T, path string, states map[string]mygo.WindowState) {
	t.Helper()
	data, err := json.Marshal(states)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readWindowStateFile(t *testing.T, path string) map[string]mygo.WindowState {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal(data, &states); err != nil {
		t.Fatal(err)
	}
	return states
}
