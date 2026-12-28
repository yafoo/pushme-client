package ui

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	detailStateFileName  = "detail-state.json"
	detailStateVersion   = 1
	detailStateSaveDelay = 250 * time.Millisecond
)

// dataDetailState is the part of a compact detail window that MyGo's
// window-state store does not remember. Geometry lives there under a
// per-message StateKey; this record owns whether the window was open and its
// appearance.
type dataDetailState struct {
	Open        bool             `json:"open"`
	Radius      int              `json:"radius"`
	AlwaysOnTop bool             `json:"alwaysOnTop"`
	Background  detailBackground `json:"background,omitempty"`
}

func defaultDataDetailState() dataDetailState {
	return dataDetailState{Radius: defaultWindowCornerRadius}
}

type dataDetailStateFile struct {
	Version     int                        `json:"version"`
	DataDetails map[string]dataDetailState `json:"dataDetails"`
}

// detailStateStore is shared by all data detail windows. Disk writes are
// atomic; radius changes during a drag are coalesced so the native drag never
// waits for a file write on every DIP.
type detailStateStore struct {
	mu    sync.Mutex
	path  string
	value dataDetailStateFile
	dirty bool
	delay time.Duration
	timer *time.Timer
}

func detailStatePath(settingPath string) string {
	return filepath.Join(filepath.Dir(settingPath), detailStateFileName)
}

func newDetailStateStore(path string) *detailStateStore {
	s := &detailStateStore{
		path:  path,
		delay: detailStateSaveDelay,
		value: dataDetailStateFile{
			Version:     detailStateVersion,
			DataDetails: make(map[string]dataDetailState),
		},
	}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s
	case err != nil:
		log.Printf("读取数据详情状态失败: %v", err)
		return s
	}
	var loaded dataDetailStateFile
	if err := json.Unmarshal(data, &loaded); err != nil {
		log.Printf("解析数据详情状态失败: %v", err)
		return s
	}
	if loaded.Version != detailStateVersion {
		log.Printf("数据详情状态版本不受支持: %d", loaded.Version)
		return s
	}
	if loaded.DataDetails == nil {
		loaded.DataDetails = make(map[string]dataDetailState)
	}
	for key, state := range loaded.DataDetails {
		if state.Radius < 0 {
			state.Radius = 0
		}
		state.Background = normalizeDetailBackground(state.Background)
		loaded.DataDetails[key] = state
	}
	s.value = loaded
	return s
}

func (s *detailStateStore) get(id uint) (dataDetailState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.value.DataDetails[idString(id)]
	return state, ok
}

// set replaces one record. immediate is used for discrete changes such as
// opening, closing or toggling pin; radius drags use the debounced path.
func (s *detailStateStore) set(id uint, state dataDetailState, immediate bool) {
	if state.Radius < 0 {
		state.Radius = 0
	}
	state.Background = normalizeDetailBackground(state.Background)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.value.DataDetails == nil {
		s.value.DataDetails = make(map[string]dataDetailState)
	}
	s.value.DataDetails[idString(id)] = state
	s.dirty = true
	if immediate {
		s.saveLocked()
	} else {
		s.scheduleLocked()
	}
}

func (s *detailStateStore) remove(id uint, immediate bool) {
	key := idString(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.value.DataDetails[key]; !ok {
		return
	}
	delete(s.value.DataDetails, key)
	s.dirty = true
	if immediate {
		s.saveLocked()
	} else {
		s.scheduleLocked()
	}
}

// openIDs returns the valid message IDs whose details should be restored,
// in ascending order so startup opens them predictably.
func (s *detailStateStore) openIDs() []uint {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]uint, 0, len(s.value.DataDetails))
	for key, state := range s.value.DataDetails {
		if !state.Open {
			continue
		}
		value, err := strconv.ParseUint(key, 10, 64)
		if err != nil || value == 0 || uint64(uint(value)) != value {
			continue
		}
		ids = append(ids, uint(value))
	}
	slices.Sort(ids)
	return ids
}

func (s *detailStateStore) scheduleLocked() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(s.delay, func() {
		_ = s.flush()
	})
}

// flush writes pending changes now and cancels a scheduled debounce. It is
// called before windows are destroyed on quit and by tests.
func (s *detailStateStore) flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if !s.dirty {
		return nil
	}
	return s.saveLocked()
}

func (s *detailStateStore) saveLocked() error {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	data, err := json.MarshalIndent(s.value, "", "  ")
	if err != nil {
		log.Printf("生成数据详情状态失败: %v", err)
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("保存数据详情状态失败: %v", err)
		return err
	}
	tmp, err := os.CreateTemp(dir, "detail-state-*.tmp")
	if err != nil {
		log.Printf("保存数据详情状态失败: %v", err)
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		log.Printf("保存数据详情状态失败: %v", err)
		return err
	}
	if err := tmp.Close(); err != nil {
		log.Printf("保存数据详情状态失败: %v", err)
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		log.Printf("保存数据详情状态失败: %v", err)
		return err
	}
	s.dirty = false
	return nil
}

// applyDataDetailOptions adds the per-window state that the generic compact
// detail defaults cannot know. StateKey makes MyGo restore position, size,
// maximized and full-screen state before the window is first shown.
func applyDataDetailOptions(opts *mygo.WindowOptions, id uint, state dataDetailState) {
	opts.StateKey = dataDetailStateKey(id)
	opts.AlwaysOnTop = state.AlwaysOnTop
}

func dataDetailStateKey(id uint) string {
	return "data-detail:" + idString(id)
}
