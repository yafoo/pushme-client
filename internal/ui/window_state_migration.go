package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

const (
	mygoWindowStateFileName = "window-state.json"

	// Older builds let MyGo keep the invisible left, right and bottom resize
	// border around the visible page. These are its widths in DIPs. The new
	// frame makes the outer rectangle equal to the page, so saved bounds from
	// those builds describe the old outer rectangle and must be converted to
	// keep the same visible position and size.
	legacyFrameSideInsetDIP   = 8
	legacyFrameBottomInsetDIP = 8

	// The marker is an unused state key. MyGo preserves it with the other
	// entries, which distinguishes migrated visible bounds from the legacy
	// outer bounds on later launches.
	legacyFrameMigratedKey = "__pushme_visible_frame_v1"
)

// migrateLegacyWindowStates converts MyGo's saved outer bounds once. It runs
// before the first window is created so MyGo restores the converted size
// without adding the removed transparent padding back on every launch.
func migrateLegacyWindowStates() error {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	return migrateLegacyWindowStateFile(filepath.Join(dir, mygoWindowStateFileName))
}

func migrateLegacyWindowStateFile(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal(data, &states); err != nil {
		return fmt.Errorf("解析窗口位置状态: %w", err)
	}
	if len(states) == 0 {
		return nil
	}
	if _, migrated := states[legacyFrameMigratedKey]; migrated {
		return nil
	}

	migrated := false
	for key, state := range states {
		if state.Width <= 2*legacyFrameSideInsetDIP || state.Height <= legacyFrameBottomInsetDIP {
			continue
		}
		scaleX, scaleY := 1.0, 1.0
		if state.PixelWidth > 0 {
			scaleX = float64(state.PixelWidth) / float64(state.Width)
		}
		if state.PixelHeight > 0 {
			scaleY = float64(state.PixelHeight) / float64(state.Height)
		}

		// Keep the visible page where it was: the old client started one
		// side inset to the right of the outer rectangle and had no top
		// inset. Its width and height excluded both sides and the bottom.
		state.X += legacyFrameSideInsetDIP
		state.Width -= 2 * legacyFrameSideInsetDIP
		state.Height -= legacyFrameBottomInsetDIP
		if state.PixelWidth > 0 {
			state.PixelX += int(math.Round(float64(legacyFrameSideInsetDIP) * scaleX))
			state.PixelWidth -= int(math.Round(float64(2*legacyFrameSideInsetDIP) * scaleX))
		}
		if state.PixelHeight > 0 {
			state.PixelHeight -= int(math.Round(float64(legacyFrameBottomInsetDIP) * scaleY))
		}
		states[key] = state
		migrated = true
	}
	if !migrated {
		return nil
	}
	states[legacyFrameMigratedKey] = mygo.WindowState{Width: 1, Height: 1}
	out, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "window-state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
