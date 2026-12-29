package ui

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// SVG messages are untrusted. The native parser is only used for bounded
	// documents that it can draw in full; anything else stays in the sandboxed
	// WebView renderer, which has the browser SVG feature set.
	maxNativeSVGBytes = 2 << 20
	maxNativeSVGSize  = 1_000_000
	maxNativeSVGItems = 32
)

// nativeSVGCache keeps the parsed document across view rebuilds. Parsing on
// every hover/signal update would be wasteful for large illustrations. A nil
// entry records a document that should use the WebView fallback.
var nativeSVGCache = struct {
	sync.Mutex
	docs  map[string]*ui.SVG
	order []string
}{docs: make(map[string]*ui.SVG)}

// nativeSVG returns a parsed illustration only when MyGo can draw the whole
// document at a well-defined aspect ratio. Native SVG is static vector drawing:
// no script runs and unsupported features are not silently dropped — those
// documents take the existing WebView path instead.
func nativeSVG(content string) (*ui.SVG, bool) {
	if content == "" || len(content) > maxNativeSVGBytes {
		return nil, false
	}
	nativeSVGCache.Lock()
	doc, seen := nativeSVGCache.docs[content]
	nativeSVGCache.Unlock()
	if seen {
		return doc, doc != nil
	}

	var parsed *ui.SVG
	if candidate, err := ui.ParseSVG([]byte(content)); err == nil && len(candidate.Unsupported()) == 0 {
		w, h := candidate.Size()
		// MyGo uses 300x150 when the document supplies no intrinsic size. A
		// zero or absurd intrinsic size has no sensible height:auto equivalent.
		if w > 0 && h > 0 && w <= maxNativeSVGSize && h <= maxNativeSVGSize && !math.IsNaN(float64(w)) && !math.IsNaN(float64(h)) {
			ratio := float64(w) / float64(h)
			if ratio >= 0.01 && ratio <= 100 {
				parsed = candidate
			}
		}
	}

	nativeSVGCache.Lock()
	if _, exists := nativeSVGCache.docs[content]; !exists {
		nativeSVGCache.docs[content] = parsed
		nativeSVGCache.order = append(nativeSVGCache.order, content)
		for len(nativeSVGCache.order) > maxNativeSVGItems {
			oldest := nativeSVGCache.order[0]
			nativeSVGCache.order = nativeSVGCache.order[1:]
			delete(nativeSVGCache.docs, oldest)
		}
	}
	nativeSVGCache.Unlock()
	return parsed, parsed != nil
}

// nativeSVGBlock draws an SVG in its own colors at the available width and
// at the intrinsic aspect ratio, like the original renderer's width:100%;
// height:auto. MyGo rasterizes the vector for the displayed size and caches it.
func nativeSVGBlock(doc *ui.SVG) {
	if doc == nil {
		return
	}
	w, h := doc.Size()
	// Image gives itself the SVG's intrinsic height as a base style. Replace
	// that height with Auto as well as setting the ratio: otherwise the image
	// keeps its full intrinsic height when the width shrinks, and the fitted
	// picture is centered in a tall empty box.
	ui.Image(doc).Label("SVG 消息").Style(s.Width(s.Fill), s.Height(s.Auto), s.AspectRatio(w/h))
}
