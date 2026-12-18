package ui

import (
	"embed"
	"io/fs"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed all:renderer
var rendererRoot embed.FS

//go:embed assets/logo.png
var logoPNG []byte

//go:embed assets/icons/*.svg
var iconFS embed.FS

var decodedIcons sync.Map

func nativeIcon(name string) ui.ImageSource {
	if img, ok := decodedIcons.Load(name); ok {
		return img.(ui.ImageSource)
	}
	data, err := iconFS.ReadFile("assets/icons/" + name + ".svg")
	if err != nil {
		return nil
	}
	img, err := ui.DecodeImage(data)
	if err != nil {
		return nil
	}
	decodedIcons.Store(name, img)
	return img
}

func rendererFS() fs.FS {
	sub, err := fs.Sub(rendererRoot, "renderer")
	if err != nil {
		panic(err)
	}
	return sub
}
