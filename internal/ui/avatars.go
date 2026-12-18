package ui

import (
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const maxAvatarCache = 64

type avatarEntry struct {
	image   ui.ImageSource
	loading bool
}

var avatarImages = struct {
	sync.Mutex
	items   map[string]*avatarEntry
	order   []string
	version *ui.Signal[int]
}{
	items:   make(map[string]*avatarEntry),
	version: ui.NewSignal(0),
}

// avatarSource returns an already decoded avatar. The first miss starts a
// bounded background download and wakes the UI when the picture is ready.
// Failed downloads stay as a letter avatar until evicted from the LRU cache.
func avatarSource(face string) ui.ImageSource {
	if !strings.HasPrefix(face, "http://") && !strings.HasPrefix(face, "https://") {
		return nil
	}
	avatarImages.Lock()
	if entry, ok := avatarImages.items[face]; ok {
		img := entry.image
		avatarImages.Unlock()
		return img
	}
	entry := &avatarEntry{loading: true}
	avatarImages.items[face] = entry
	avatarImages.order = append(avatarImages.order, face)
	for len(avatarImages.order) > maxAvatarCache {
		oldest := avatarImages.order[0]
		avatarImages.order = avatarImages.order[1:]
		delete(avatarImages.items, oldest)
	}
	avatarImages.Unlock()
	go loadAvatar(face, entry)
	return nil
}

func loadAvatar(face string, entry *avatarEntry) {
	var img ui.ImageSource
	data, err := fetchImage(face)
	if err == nil {
		// Avatars are displayed at 42 DIP at most. Decode them small instead
		// of retaining a full-resolution photo in the bounded cache.
		if bitmap, decodeErr := ui.DecodeBitmapScaled(data, 128); decodeErr == nil {
			img = bitmap
		} else if svg, svgErr := ui.DecodeImage(data); svgErr == nil {
			img = svg
		}
	}
	avatarImages.Lock()
	entry.image = img
	entry.loading = false
	avatarImages.Unlock()
	mygo.RunOnMain(func() {
		avatarImages.version.Set(avatarImages.version.Peek() + 1)
	})
}
