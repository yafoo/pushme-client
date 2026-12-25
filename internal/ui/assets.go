package ui

import (
	"embed"
	"fmt"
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

// appLogo is the embedded brand mark, decoded once for use inside the
// window's own caption bar. The executable and tray use the original PNG.
var appLogo = mustDecodeAppLogo()

func mustDecodeAppLogo() *ui.Bitmap {
	img, err := ui.DecodeBitmap(logoPNG)
	if err != nil {
		panic(fmt.Sprintf("decode embedded app logo: %v", err))
	}
	return img
}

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
